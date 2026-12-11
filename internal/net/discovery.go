package net

import (
	"encoding/json"
	"net"
	"sync"
	"time"

	"maomaotong/internal/model"
)

// Discovery UDP 广播发现：每5秒喊一次、收到即按设备ID更新。
// IP 可变没关系，认设备ID；监听绑 0.0.0.0，换网卡不影响。
// mDNS 可在此基础上叠加（第二期），此处用 UDP 广播兜底、跨系统最稳。
type Discovery struct {
	self       model.Settings
	mu         sync.Mutex
	devices    map[string]model.Device
	OnDiscover func(model.Device)
	OnOffline  func(model.Device)
}

func NewDiscovery() *Discovery {
	return &Discovery{devices: map[string]model.Device{}}
}

func (d *Discovery) SetSelf(s model.Settings) {
	d.mu.Lock()
	d.self = s
	d.mu.Unlock()
}

func (d *Discovery) List() []model.Device {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]model.Device, 0, len(d.devices))
	for _, v := range d.devices {
		// 实时按最后听到时间判定，避免长时间不刷新
		v.Online = time.Since(v.LastSeen) <= 16*time.Second
		out = append(out, v)
	}
	return out
}

func (d *Discovery) SetDevice(dev model.Device) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.devices[dev.ID] = dev
}

func (d *Discovery) Get(id string) (model.Device, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.devices[id]
	return v, ok
}

const discoveryPort = 53318

// Start 广播发送 + 监听接收（两个 goroutine）
func (d *Discovery) Start(stop <-chan struct{}) {
	go d.listen(stop)
	go d.broadcast(stop)
	go d.sweep(stop)
}

// 离线判定：广播每 5 秒一次，超过 16 秒没听到就标记离线（容忍丢包）
func (d *Discovery) sweep(stop <-chan struct{}) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
			d.mu.Lock()
			var wentOffline []model.Device
			for id, dev := range d.devices {
				if dev.Online && time.Since(dev.LastSeen) > 16*time.Second {
					dev.Online = false
					d.devices[id] = dev
					wentOffline = append(wentOffline, dev)
				}
			}
			cb := d.OnOffline
			d.mu.Unlock()
			if cb != nil {
				for _, dev := range wentOffline {
					cb(dev)
				}
			}
		}
	}
}

func subnetBroadcastAddrs() []*net.UDPAddr {
	seen := map[string]bool{}
	var out []*net.UDPAddr
	add := func(ip net.IP) {
		s := ip.String()
		if seen[s] {
			return
		}
		seen[s] = true
		if a, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(s, "53318")); err == nil {
			out = append(out, a)
		}
	}
	add(net.ParseIP("255.255.255.255"))
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil {
				continue
			}
			ip4 := ipnet.IP.To4()
			mask := ipnet.Mask
			if len(mask) != net.IPv4len {
				continue
			}
			bcast := make(net.IP, net.IPv4len)
			for i := 0; i < net.IPv4len; i++ {
				bcast[i] = ip4[i] | (^mask[i])
			}
			add(bcast)
		}
	}
	return out
}

func (d *Discovery) broadcast(stop <-chan struct{}) {
	conn, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return
	}
	defer conn.Close()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	send := func() {
		d.mu.Lock()
		p := model.Packet{Type: "hello", FromID: d.self.DeviceID, Nickname: d.self.Nickname, Department: d.self.Department, Port: d.self.Port}
		d.mu.Unlock()
		b, _ := json.Marshal(p)
		for _, a := range subnetBroadcastAddrs() {
			_, _ = conn.WriteTo(b, a)
		}
	}
	send()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
			send()
		}
	}
}

func (d *Discovery) listen(stop <-chan struct{}) {
	conn, err := net.ListenPacket("udp4", ":53318")
	if err != nil {
		return
	}
	defer conn.Close()
	go func() { <-stop; conn.Close() }()
	buf := make([]byte, 4096)
	for {
		n, addr, err := conn.ReadFrom(buf)
		if err != nil {
			return
		}
		var p model.Packet
		if json.Unmarshal(buf[:n], &p) != nil || p.Type != "hello" || p.FromID == "" {
			continue
		}
		d.mu.Lock()
		if p.FromID == d.self.DeviceID {
			d.mu.Unlock()
			continue
		}
		ip := ""
		if ua, ok := addr.(*net.UDPAddr); ok {
			ip = ua.IP.String()
		}
		dev := model.Device{ID: p.FromID, Nickname: p.Nickname, Department: p.Department, IP: ip, Port: p.Port, Online: true, LastSeen: time.Now()}
		if old, ok := d.devices[p.FromID]; ok {
			dev.Paired = old.Paired
		}
		d.devices[p.FromID] = dev
		cb := d.OnDiscover
		d.mu.Unlock()
		if cb != nil {
			cb(dev)
		}
	}
}
