package net

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"maomaotong/internal/model"
)

type Server struct {
	self         model.Settings
	cert         tls.Certificate
	disc         *Discovery
	conns        sync.Map
	OnPacket     func(p model.Packet)
	VerifyPeer   func(deviceID, fingerprint string) bool
	OnDisconnect func(deviceID string)
}

type connWrap struct {
	c    net.Conn
	w    *bufio.Writer
	mu   sync.Mutex
	peer string
	fp   string
}

func NewServer() *Server                    { return &Server{} }
func (s *Server) SetSelf(st model.Settings) { s.self = st }
func (s *Server) SetCert(c tls.Certificate)  { s.cert = c }
func (s *Server) Port() int                  { return s.self.Port }
func (s *Server) SetDiscovery(d *Discovery)  { s.disc = d }

func (s *Server) FingerprintOf(deviceID string) string {
	if v, ok := s.conns.Load(deviceID); ok {
		return v.(*connWrap).fp
	}
	return ""
}

func (s *Server) Start() error {
	cfg := ServerTLSConfig(s.cert)
	ln, err := tls.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", s.self.Port), cfg)
	if err != nil {
		for p := s.self.Port + 1; p < s.self.Port+20; p++ {
			ln, err = tls.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", p), cfg)
			if err == nil {
				s.self.Port = p
				break
			}
		}
		if err != nil {
			return err
		}
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.handle(c)
		}
	}()
	return nil
}

func peerFP(c net.Conn) string {
	if tc, ok := c.(*tls.Conn); ok {
		st := tc.ConnectionState()
		if len(st.PeerCertificates) > 0 {
			return Fingerprint(st.PeerCertificates[0].Raw)
		}
	}
	return ""
}

func (s *Server) readLines(w *connWrap, sc *bufio.Scanner) {
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var p model.Packet
		if json.Unmarshal(line, &p) != nil {
			continue
		}
		if p.FromID == "" {
			p.FromID = w.peer
		}
		if w.peer == "" && p.FromID != "" {
			w.peer = p.FromID
			if w.fp != "" && s.VerifyPeer != nil && !s.VerifyPeer(p.FromID, w.fp) {
				w.c.Close()
				return
			}
			s.conns.Store(p.FromID, w)
		}
		if p.Fingerprint == "" {
			p.Fingerprint = w.fp
		}
		if s.OnPacket != nil {
			s.OnPacket(p)
		}
	}
}

func (s *Server) handle(c net.Conn) {
	if tc, ok := c.(*tls.Conn); ok {
		_ = tc.Handshake()
	}
	w := &connWrap{c: c, w: bufio.NewWriter(c), fp: peerFP(c)}
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 1024*1024), 8*1024*1024)
	s.readLines(w, sc)
	if w.peer != "" {
		s.conns.Delete(w.peer)
		if s.OnDisconnect != nil {
			s.OnDisconnect(w.peer)
		}
	}
	c.Close()
}

func (w *connWrap) sendRaw(b []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, _ = w.w.Write(b)
	_ = w.w.Flush()
}

func (s *Server) Send(toID string, p model.Packet) error {
	if p.FromID == "" {
		p.FromID = s.self.DeviceID
	}
	if p.Fingerprint == "" {
		p.Fingerprint = s.self.Fingerprint
	}
	p.ToID = toID
	b, _ := json.Marshal(p)
	b = append(b, '\n')
	if v, ok := s.conns.Load(toID); ok {
		v.(*connWrap).sendRaw(b)
		return nil
	}
	if s.disc == nil {
		return fmt.Errorf("未发现设备")
	}
	dev, ok := s.disc.Get(toID)
	if !ok || dev.IP == "" {
		return fmt.Errorf("设备 %s 不在线或无地址", toID)
	}
	d := net.Dialer{Timeout: 3 * time.Second}
	c, err := tls.DialWithDialer(&d, "tcp", net.JoinHostPort(dev.IP, strconv.Itoa(dev.Port)), ClientTLSConfig(s.cert))
	if err != nil {
		return err
	}
	fp := peerFP(c)
	if s.VerifyPeer != nil && !s.VerifyPeer(toID, fp) {
		c.Close()
		return fmt.Errorf("对方证书指纹不匹配，已拒绝连接")
	}
	w := &connWrap{c: c, w: bufio.NewWriter(c), peer: toID, fp: fp}
	s.conns.Store(toID, w)
	go func() {
		sc := bufio.NewScanner(c)
		sc.Buffer(make([]byte, 1024*1024), 8*1024*1024)
		s.readLines(w, sc)
		s.conns.Delete(toID)
		if s.OnDisconnect != nil {
			s.OnDisconnect(toID)
		}
		c.Close()
	}()
	w.sendRaw(b)
	return nil
}

func (s *Server) CloseConn(deviceID string) {
	if v, ok := s.conns.Load(deviceID); ok {
		v.(*connWrap).c.Close()
		s.conns.Delete(deviceID)
	}
}
