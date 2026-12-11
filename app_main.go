package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"maomaotong/internal/model"
	lan "maomaotong/internal/net"
	"maomaotong/internal/store"
)

const chunkSize = 256 * 1024

type App struct {
	ctx         context.Context
	store       *store.Store
	disc        *lan.Discovery
	server      *lan.Server
	self        model.Settings
	mu          sync.Mutex
	pendingPair map[string]string
	paused      map[string]bool
	cancelled   map[string]bool
	sending     map[string]bool
	recvFiles   map[string]*os.File
	recvMu      sync.Mutex
}

func NewApp() *App {
	return &App{pendingPair: map[string]string{}, paused: map[string]bool{}, cancelled: map[string]bool{}, sending: map[string]bool{}, recvFiles: map[string]*os.File{}}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func oldExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	st, err := store.Open()
	if err != nil {
		runtime.LogError(ctx, err.Error())
		return
	}
	a.store = st
	s := st.Settings()
	if s.DeviceID == "" {
		s.DeviceID = newID()
		if home, err := os.UserHomeDir(); err == nil {
			s.ReceiveDir = filepath.Join(home, "Documents", "MaoMaoTong")
			_ = os.MkdirAll(s.ReceiveDir, 0o755)
		}
		_ = st.SaveSettings(s)
	}
	dir, _ := store.AppDir()
	cert, fp, err := lan.LoadOrCreateCert(dir)
	if err != nil {
		runtime.LogError(ctx, "证书生成失败: "+err.Error())
	} else {
		s.Fingerprint = fp
	}
	a.self = s
	// 保留期自动清理 + 自启同步（同时删过期接收实体文件防膨胀）
	if s.RetainDays <= 0 {
		s.RetainDays = 30
		a.self.RetainDays = 30
	}
	for _, p := range st.CleanupOld(s.RetainDays) {
		_ = os.Remove(p)
	}
	if s.AutoStart {
		_ = setAutoStart(true, "")
	}
	_ = runtime.InitializeNotifications(ctx)
	a.disc = lan.NewDiscovery()
	a.disc.SetSelf(s)
	a.disc.OnOffline = func(d model.Device) {
		a.emit("device:found", a.deviceView(d.ID))
	}
	a.disc.OnDiscover = func(d model.Device) {
		if fpSaved := st.PairedFingerprint(d.ID); fpSaved != "" {
			d.Paired = true
			d.Fingerprint = fpSaved
		}
		st.UpsertDevice(d)
		a.emit("device:found", d)
		a.resendPending(d.ID)
		a.resendPendingFiles(d.ID)
	}
	a.server = lan.NewServer()
	a.server.SetSelf(s)
	a.server.SetCert(cert)
	a.server.SetDiscovery(a.disc)
	a.server.VerifyPeer = func(deviceID, fingerprint string) bool {
		saved := st.PairedFingerprint(deviceID)
		if saved == "" {
			return true
		}
		return saved == fingerprint
	}
	a.server.OnPacket = a.onPacket
	if err := a.server.Start(); err != nil {
		runtime.LogError(ctx, "监听失败: "+err.Error())
	} else {
		a.self.Port = a.server.Port()
		a.disc.SetSelf(a.self)
	}
	go a.disc.Start(make(chan struct{}))
}

func (a *App) emit(name string, data any) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, name, data)
	}
}

func genPairCode() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
	return fmt.Sprintf("%06d", n.Int64())
}

func (a *App) RequestPair(deviceID string) (string, error) {
	code := genPairCode()
	a.mu.Lock()
	a.pendingPair[deviceID] = code
	a.mu.Unlock()
	err := a.server.Send(deviceID, model.Packet{Type: "pair_request", PairCode: code, Nickname: a.self.Nickname})
	if err != nil {
		return "", err
	}
	nick := deviceID
	if d, ok := a.disc.Get(deviceID); ok {
		nick = d.Nickname
	}
	a.emit("pair:request", model.PairRequest{DeviceID: deviceID, Nickname: nick, Code: code, Outgoing: true})
	return code, nil
}

func (a *App) ConfirmPair(deviceID string) error {
	fp := a.server.FingerprintOf(deviceID)
	if fp == "" {
		return fmt.Errorf("与对方的连接已断开，无法确认配对，请重新发起配对")
	}
	a.store.SetPaired(deviceID, fp)
	code := ""
	a.mu.Lock()
	code = a.pendingPair[deviceID]
	a.mu.Unlock()
	a.emit("pair:done", deviceID)
	a.emit("device:found", a.deviceView(deviceID))
	return a.server.Send(deviceID, model.Packet{Type: "pair_confirm", PairCode: code})
}

func (a *App) deviceView(id string) model.Device {
	if d, ok := a.disc.Get(id); ok {
		if fp := a.store.PairedFingerprint(id); fp != "" {
			d.Paired = true
			d.Fingerprint = fp
		}
		return d
	}
	return model.Device{ID: id}
}

func (a *App) onPacket(p model.Packet) {
	isPair := p.Type == "pair_request" || p.Type == "pair_confirm"
	if !isPair && p.FromID != "" && !a.store.IsPaired(p.FromID) {
		if p.Type == "chat" || strings.HasPrefix(p.Type, "file_") {
			return
		}
	}
	switch p.Type {
	case "pair_request":
		// 应答方必须存下对方发来的配对码，确认时原样回传，发起方才校验得过
		a.mu.Lock()
		a.pendingPair[p.FromID] = p.PairCode
		a.mu.Unlock()
		nick := p.Nickname
		if d, ok := a.disc.Get(p.FromID); ok && d.Nickname != "" {
			nick = d.Nickname
		}
		a.emit("pair:request", model.PairRequest{DeviceID: p.FromID, Nickname: nick, Code: p.PairCode, Outgoing: false})
	case "pair_confirm":
		a.mu.Lock()
		expect, ok := a.pendingPair[p.FromID]
		a.mu.Unlock()
		fp := p.Fingerprint
		if fp == "" {
			fp = a.server.FingerprintOf(p.FromID)
		}
		if ok && p.PairCode == expect && p.PairCode != "" && fp != "" {
			a.store.SetPaired(p.FromID, fp)
			a.mu.Lock()
			delete(a.pendingPair, p.FromID)
			a.mu.Unlock()
			a.emit("pair:done", p.FromID)
			a.emit("device:found", a.deviceView(p.FromID))
		}
	case "chat":
		m := model.Message{DeviceID: p.FromID, Direction: "in", Type: "text", Content: p.Content, Status: "unread", CreatedAt: time.Now()}
		id, _ := a.store.InsertMessage(m)
		m.ID = id
		a.emit("chat:new", m)
		a.notifyNew(p.FromID, p.Content)
		_ = a.server.Send(p.FromID, model.Packet{Type: "ack", MsgID: p.MsgID})
	case "ack":
		a.store.UpdateMessageStatus(p.MsgID, "delivered")
		a.emit("chat:ack", map[string]any{"msgId": p.MsgID, "from": p.FromID})
	case "file_offer":
		a.onFileOffer(p)
	case "file_accept":
		a.onFileAccept(p)
	case "file_reject":
		if t, ok := a.store.TransferByTID(p.TID); ok {
			a.store.UpdateTransfer(t.ID, "rejected", t.DoneBytes, "")
			a.store.UpdateMessageStatusByTransfer(t.ID, "failed")
			a.emitTransfer(t.ID)
		}
	case "file_chunk":
		a.onFileChunk(p)
	case "file_done":
		a.onFileDone(p)
	case "file_cancel":
		a.mu.Lock()
		a.cancelled[p.TID] = true
		a.mu.Unlock()
		if t, ok := a.store.TransferByTID(p.TID); ok {
			a.store.UpdateTransfer(t.ID, "failed", t.DoneBytes, "")
			a.emitTransfer(t.ID)
		}
		a.closeRecv(p.TID)
	}
}

func (a *App) emitTransfer(id int64) {
	for _, t := range a.transferList() {
		if t.ID == id {
			a.emit("transfer:update", t)
			return
		}
	}
}

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

func (a *App) SendFile(deviceID, path string) (model.Transfer, error) {
	if !a.store.IsPaired(deviceID) {
		return model.Transfer{}, fmt.Errorf("请先配对后再发送文件")
	}
	sha, size, err := hashFile(path)
	if err != nil {
		return model.Transfer{}, err
	}
	tid := sha[:16] + "-" + fmt.Sprint(size)
	name := filepath.Base(path)
	t := model.Transfer{DeviceID: deviceID, Direction: "out", FileName: name, FileSize: size, Status: "waiting", Sha256: sha, LocalPath: path, TID: tid, CreatedAt: time.Now()}
	tidDB, err := a.store.InsertTransfer(t)
	if err != nil {
		return t, err
	}
	t.ID = tidDB
	msg := model.Message{DeviceID: deviceID, Direction: "out", Type: "file", Content: name, FileName: name, FileSize: size, TransferID: tidDB, TID: tid, Status: "sending", CreatedAt: time.Now()}
	mid, _ := a.store.InsertMessage(msg)
	msg.ID = mid
	a.emit("chat:new", msg)
	a.emit("transfer:update", t)
	if err := a.server.Send(deviceID, model.Packet{Type: "file_offer", TID: tid, FileName: name, FileSize: size, Sha256: sha}); err != nil {
		// 对方不在线：保持 waiting + 消息 sending，对方上线后 OnDiscover 自动重发 offer
		a.store.UpdateTransfer(tidDB, "waiting", 0, "")
		a.emitTransfer(tidDB)
		return t, nil
	}
	_ = mid
	return t, nil
}

// resendPendingFiles 对方上线后重发等待中的文件 offer（去重：只发 waiting）
func (a *App) resendPendingFiles(deviceID string) {
	for _, t := range a.store.PendingFileOffers(deviceID) {
		if t.Status != "waiting" {
			// failed 多为已取消/校验问题，自动重发会骚扰；仅自动重发 waiting。
			// 但发送当时 offer 失败旧逻辑标记 failed 的任务在 pending 查询里含 failed，
			// 为兼容已存在的 failed 等待任务：源文件仍存在且未被显式取消时也重发一次 offer。
			if t.Status == "failed" {
				if _, err := os.Stat(t.LocalPath); err != nil {
					continue
				}
			} else {
				continue
			}
		}
		_ = a.server.Send(deviceID, model.Packet{Type: "file_offer", TID: t.TID, FileName: t.FileName, FileSize: t.FileSize, Sha256: t.Sha256})
	}
}

// peerDirName 生成某联系人的收件子目录名：对方注册用户名（清洗非法字符）。
// 用户名即身份，文件夹直接用用户名，干净不带 ID 后缀；无用户名时用“未知设备”。
func (a *App) peerDirName(deviceID string) string {
	nick := ""
	if a.disc != nil {
		if d, ok := a.disc.Get(deviceID); ok {
			nick = strings.TrimSpace(d.Nickname)
		}
	}
	if nick == "" && a.store != nil {
		nick = strings.TrimSpace(a.store.DeviceNickname(deviceID))
	}
	if nick == "" {
		nick = "未知设备"
	}
	var b strings.Builder
	for _, r := range nick {
		if r < 0x20 || strings.ContainsRune(`\/:*?"<>|`, r) {
			continue
		}
		b.WriteRune(r)
	}
	name := strings.TrimSpace(b.String())
	if name == "" {
		name = "未知设备"
	}
	if len([]rune(name)) > 40 {
		name = string([]rune(name)[:40])
	}
	return name
}

// peerDir 返回某联系人的收件目录（默认接收目录 / 联系人），并确保存在。
func (a *App) peerDir(deviceID string) string {
	dir := filepath.Join(a.self.ReceiveDir, a.peerDirName(deviceID))
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

// peerPartPath 返回某联系人下某传输的分片路径。
func (a *App) peerPartPath(deviceID, tid string) string {
	return filepath.Join(a.peerDir(deviceID), "."+tid+".part")
}

// peerFinalPath 返回某联系人下接收完成文件的落盘路径（重名自动加短码）。
func (a *App) peerFinalPath(deviceID, fileName string) string {
	dir := a.peerDir(deviceID)
	finalPath := filepath.Join(dir, fileName)
	if _, err := os.Stat(finalPath); err == nil {
		finalPath = filepath.Join(dir, fmt.Sprintf("%s (%s)%s", strings.TrimSuffix(fileName, filepath.Ext(fileName)), newID()[:4], filepath.Ext(fileName)))
	}
	return finalPath
}

func (a *App) notifyNew(fromID, preview string) {
	if !a.self.Notify || a.ctx == nil {
		return
	}
	nick := fromID
	if d, ok := a.disc.Get(fromID); ok && d.Nickname != "" {
		nick = d.Nickname
	}
	if len(preview) > 60 {
		preview = preview[:60] + "…"
	}
	_ = runtime.SendNotification(a.ctx, runtime.NotificationOptions{ID: "msg-" + fmt.Sprint(time.Now().UnixMilli()), Title: nick, Body: preview})
}

func (a *App) onFileOffer(p model.Packet) {
	partPath := a.peerPartPath(p.FromID, p.TID)
	t, exists := a.store.TransferByTID(p.TID)
	if exists && t.Status == "done" {
		exists = false
		_ = os.Remove(partPath)
	}
	nick := p.Nickname
	if d, ok := a.disc.Get(p.FromID); ok && d.Nickname != "" {
		nick = d.Nickname
	}
	if !exists {
		t = model.Transfer{DeviceID: p.FromID, Direction: "in", FileName: p.FileName, FileSize: p.FileSize, Status: "waiting", Sha256: p.Sha256, LocalPath: partPath, TID: p.TID, CreatedAt: time.Now()}
		id, _ := a.store.InsertTransfer(t)
		t.ID = id
		msg := model.Message{DeviceID: p.FromID, Direction: "in", Type: "file", Content: p.FileName, FileName: p.FileName, FileSize: p.FileSize, TransferID: id, TID: p.TID, Status: "waiting", CreatedAt: time.Now()}
		mid, _ := a.store.InsertMessage(msg)
		msg.ID = mid
		a.emit("chat:new", msg)
	}
	if st, err := os.Stat(partPath); err == nil {
		t.DoneBytes = st.Size()
	}
	a.emit("transfer:update", t)
	a.emit("file:offer", model.FileOffer{TID: p.TID, DeviceID: p.FromID, Nickname: nick, FileName: p.FileName, FileSize: p.FileSize})
}

func (a *App) AcceptFile(tid string) error {
	t, ok := a.store.TransferByTID(tid)
	if !ok {
		return fmt.Errorf("传输任务不存在")
	}
	partPath := a.peerPartPath(t.DeviceID, tid)
	if _, err := os.Stat(partPath); err != nil {
		// 旧分片在根目录：继续用旧路径续传，不丢已下部分
		if old := filepath.Join(a.self.ReceiveDir, "."+tid+".part"); oldExists(old) {
			partPath = old
		}
	}
	var offset int64
	if st, err := os.Stat(partPath); err == nil && st.Size() <= t.FileSize {
		offset = st.Size()
	} else if err == nil {
		_ = os.Remove(partPath)
	}
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	a.recvMu.Lock()
	a.recvFiles[tid] = f
	a.recvMu.Unlock()
	a.store.UpdateTransfer(t.ID, "sending", offset, partPath)
	a.store.UpdateMessageStatusByTransfer(t.ID, "sending")
	a.emitTransfer(t.ID)
	return a.server.Send(t.DeviceID, model.Packet{Type: "file_accept", TID: tid, Offset: offset})
}

func (a *App) RejectFile(tid string) error {
	t, ok := a.store.TransferByTID(tid)
	if !ok {
		return fmt.Errorf("传输任务不存在")
	}
	a.store.UpdateTransfer(t.ID, "rejected", t.DoneBytes, "")
	a.store.UpdateMessageStatusByTransfer(t.ID, "failed")
	a.emitTransfer(t.ID)
	return a.server.Send(t.DeviceID, model.Packet{Type: "file_reject", TID: tid})
}

func (a *App) onFileAccept(p model.Packet) {
	t, ok := a.store.TransferByTID(p.TID)
	if !ok {
		return
	}
	a.store.UpdateTransfer(t.ID, "sending", p.Offset, t.LocalPath)
	go a.sendChunks(t, p.Offset)
}

func (a *App) sendChunks(t model.Transfer, offset int64) {
	a.mu.Lock()
	if a.sending[t.TID] {
		a.mu.Unlock()
		return
	}
	a.sending[t.TID] = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.sending, t.TID)
		a.mu.Unlock()
	}()
	f, err := os.Open(t.LocalPath)
	if err != nil {
		a.store.UpdateTransfer(t.ID, "failed", offset, "")
		a.emitTransfer(t.ID)
		return
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return
	}
	done := offset
	buf := make([]byte, chunkSize)
	for {
		a.mu.Lock()
		if a.cancelled[t.TID] {
			a.mu.Unlock()
			a.store.UpdateTransfer(t.ID, "failed", done, "")
			a.emitTransfer(t.ID)
			return
		}
		paused := a.paused[t.TID]
		a.mu.Unlock()
		if paused {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		n, rerr := f.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			pkt := model.Packet{Type: "file_chunk", TID: t.TID, Offset: done, DoneBytes: done + int64(n), Data: base64.StdEncoding.EncodeToString(chunk)}
			if err := a.server.Send(t.DeviceID, pkt); err != nil {
				a.store.UpdateTransfer(t.ID, "failed", done, "")
				a.emitTransfer(t.ID)
				return
			}
			done += int64(n)
			a.store.UpdateTransfer(t.ID, "sending", done, "")
			nt := t
			nt.DoneBytes = done
			nt.Status = "sending"
			a.emit("transfer:update", nt)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			a.store.UpdateTransfer(t.ID, "failed", done, "")
			a.emitTransfer(t.ID)
			return
		}
	}
	a.store.UpdateTransfer(t.ID, "done", done, "")
	a.store.UpdateMessageStatusByTransfer(t.ID, "delivered")
	nt := t
	nt.DoneBytes = done
	nt.Status = "done"
	a.emit("transfer:update", nt)
	_ = a.server.Send(t.DeviceID, model.Packet{Type: "file_done", TID: t.TID, DoneBytes: done})
}

func (a *App) onFileChunk(p model.Packet) {
	data, err := base64.StdEncoding.DecodeString(p.Data)
	if err != nil || len(data) == 0 {
		return
	}
	a.recvMu.Lock()
	f, ok := a.recvFiles[p.TID]
	if !ok {
		partPath := a.peerPartPath(p.FromID, p.TID)
		if old := filepath.Join(a.self.ReceiveDir, "."+p.TID+".part"); oldExists(old) {
			partPath = old
		}
		nf, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			a.recvMu.Unlock()
			return
		}
		f = nf
		a.recvFiles[p.TID] = f
	}
	_, werr := f.WriteAt(data, p.Offset)
	a.recvMu.Unlock()
	if werr != nil {
		return
	}
	t, ok := a.store.TransferByTID(p.TID)
	if !ok {
		return
	}
	done := p.Offset + int64(len(data))
	a.store.UpdateTransfer(t.ID, "sending", done, "")
	t.DoneBytes = done
	t.Status = "sending"
	a.emit("transfer:update", t)
	if done >= t.FileSize {
		a.onFileDone(model.Packet{Type: "file_done", TID: p.TID, FromID: p.FromID})
	}
}

func (a *App) closeRecv(tid string) {
	a.recvMu.Lock()
	defer a.recvMu.Unlock()
	if f, ok := a.recvFiles[tid]; ok {
		f.Close()
		delete(a.recvFiles, tid)
	}
}

func (a *App) onFileDone(p model.Packet) {
	t, ok := a.store.TransferByTID(p.TID)
	if !ok {
		return
	}
	a.closeRecv(p.TID)
	if t.Direction == "out" {
		return
	}
	partPath := a.peerPartPath(t.DeviceID, p.TID)
	if t.LocalPath != "" {
		partPath = t.LocalPath
	}
	sha, size, err := hashFile(partPath)
	if err != nil || sha != t.Sha256 {
		a.store.UpdateTransfer(t.ID, "failed", size, "")
		a.store.UpdateMessageStatusByTransfer(t.ID, "failed")
		a.emitTransfer(t.ID)
		return
	}
	finalPath := a.peerFinalPath(t.DeviceID, t.FileName)
	if err := os.Rename(partPath, finalPath); err != nil {
		a.store.UpdateTransfer(t.ID, "failed", size, "")
		a.emitTransfer(t.ID)
		return
	}
	a.store.UpdateTransfer(t.ID, "done", size, finalPath)
	a.store.UpdateMessageStatusByTransfer(t.ID, "read")
	nt := t
	nt.Status = "done"
	nt.DoneBytes = size
	nt.LocalPath = finalPath
	a.emit("transfer:update", nt)
}

func (a *App) PauseTransfer(id int64) {
	t := a.transferByID(id)
	if t == nil {
		return
	}
	a.mu.Lock()
	a.paused[t.TID] = true
	a.mu.Unlock()
	a.store.UpdateTransfer(id, "paused", t.DoneBytes, "")
	a.emitTransfer(id)
}

func (a *App) ResumeTransfer(id int64) {
	t := a.transferByID(id)
	if t == nil {
		return
	}
	a.mu.Lock()
	a.paused[t.TID] = false
	delete(a.cancelled, t.TID)
	a.mu.Unlock()
	a.store.UpdateTransfer(id, "sending", t.DoneBytes, "")
	a.emitTransfer(id)
	if t.Direction == "out" {
		go a.sendChunks(*t, t.DoneBytes)
	} else {
		_ = a.server.Send(t.DeviceID, model.Packet{Type: "file_accept", TID: t.TID, Offset: t.DoneBytes})
	}
}

func (a *App) CancelTransfer(id int64) {
	t := a.transferByID(id)
	if t == nil {
		return
	}
	a.mu.Lock()
	a.cancelled[t.TID] = true
	a.mu.Unlock()
	a.store.UpdateTransfer(id, "failed", t.DoneBytes, "")
	a.store.UpdateMessageStatusByTransfer(id, "failed")
	a.emitTransfer(id)
	_ = a.server.Send(t.DeviceID, model.Packet{Type: "file_cancel", TID: t.TID})
}

func (a *App) transferByID(id int64) *model.Transfer {
	for _, t := range a.transferList() {
		if t.ID == id {
			tt := t
			return &tt
		}
	}
	return nil
}

func (a *App) transferList() []model.Transfer {
	ts, _ := a.store.Transfers()
	if ts == nil {
		return []model.Transfer{}
	}
	return ts
}

func (a *App) GetSettings() model.Settings {
	if a.store != nil {
		s := a.store.Settings()
		s.Fingerprint = a.self.Fingerprint
		if s.DeviceID == "" {
			s.DeviceID = a.self.DeviceID
		}
		return s
	}
	return a.self
}

// Register 本机注册：填写用户名后作为显示名与收件文件夹标识，并广播给局域网
func (a *App) Register(username, department string) error {
	username = strings.TrimSpace(username)
	if username == "" {
		return fmt.Errorf("用户名不能为空")
	}
	s := a.GetSettings()
	s.Username = username
	s.Nickname = username
	s.Registered = true
	if strings.TrimSpace(department) != "" {
		s.Department = strings.TrimSpace(department)
	}
	return a.SaveSettings(s)
}

func (a *App) SaveSettings(s model.Settings) error {
	s.DeviceID = a.self.DeviceID
	s.Fingerprint = a.self.Fingerprint
	if s.Username == "" {
		s.Username = s.Nickname
	}
	if s.RetainDays <= 0 {
		s.RetainDays = 30
	}
	if err := a.store.SaveSettings(s); err != nil {
		return err
	}
	a.self = s
	if a.disc != nil {
		a.disc.SetSelf(s)
	}
	if a.server != nil {
		a.server.SetSelf(s)
	}
	if err := setAutoStart(s.AutoStart, ""); err != nil && s.AutoStart {
		return fmt.Errorf("开机自启设置失败: %w", err)
	}
	go func() {
		for _, p := range a.store.CleanupOld(s.RetainDays) {
			_ = os.Remove(p)
		}
	}()
	return nil
}

// BackupDatabase 一键备份导出：复制当前 SQLite 到用户选择的路径
func (a *App) BackupDatabase() (string, error) {
	dest, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "备份数据库到", DefaultFilename: "maomaotong-backup-" + time.Now().Format("20060102-150405") + ".db",
	})
	if err != nil || dest == "" {
		return "", err
	}
	if err := a.store.BackupTo(dest); err != nil {
		return "", err
	}
	return dest, nil
}

func (a *App) GetDevices() []model.Device {
	if a.disc == nil {
		return []model.Device{}
	}
	devs := a.disc.List()
	out := make([]model.Device, 0, len(devs))
	for _, d := range devs {
		if fp := a.store.PairedFingerprint(d.ID); fp != "" {
			d.Paired = true
			d.Fingerprint = fp
		}
		out = append(out, d)
	}
	return out
}

func (a *App) GetConversations() []model.Conversation {
	if a.store == nil {
		return []model.Conversation{}
	}
	cs, _ := a.store.Conversations()
	seen := map[string]bool{}
	for i := range cs {
		seen[cs[i].DeviceID] = true
		// 配对状态只看本地配对记录，不随对方在线/离线变化
		if a.store.PairedFingerprint(cs[i].DeviceID) != "" {
			cs[i].Paired = true
		}
		if d, ok := a.disc.Get(cs[i].DeviceID); ok {
			cs[i].Online = d.Online
			cs[i].IP = d.IP
			cs[i].Port = d.Port
			if cs[i].Nickname == "" {
				cs[i].Nickname = d.Nickname
			}
			if cs[i].Department == "" {
				cs[i].Department = d.Department
			}
		}
	}
	if a.disc != nil {
		for _, d := range a.disc.List() {
			if !seen[d.ID] {
				cs = append(cs, model.Conversation{DeviceID: d.ID, Nickname: d.Nickname, Department: d.Department, Online: d.Online, Paired: d.Paired || a.store.PairedFingerprint(d.ID) != "", IP: d.IP, Port: d.Port})
			}
		}
	}
	return cs
}

func (a *App) GetMessages(deviceID string) []model.Message {
	ms, _ := a.store.Messages(deviceID, 100)
	if ms == nil {
		ms = []model.Message{}
	}
	a.store.MarkRead(deviceID)
	return ms
}

func (a *App) SendText(deviceID, content string) (model.Message, error) {
	if !a.store.IsPaired(deviceID) {
		return model.Message{}, fmt.Errorf("请先配对后再发送")
	}
	msg := model.Message{DeviceID: deviceID, Direction: "out", Type: "text", Content: content, Status: "sending", CreatedAt: time.Now()}
	id, err := a.store.InsertMessage(msg)
	if err != nil {
		return msg, err
	}
	msg.ID = id
	pkt := model.Packet{Type: "chat", FromID: a.self.DeviceID, ToID: deviceID, Nickname: a.self.Nickname, MsgID: id, Content: content}
	if err := a.server.Send(deviceID, pkt); err != nil {
		return msg, nil
	}
	return msg, nil
}

func (a *App) resendPending(deviceID string) {
	if !a.store.IsPaired(deviceID) {
		return
	}
	pend, _ := a.store.PendingMessages()
	for _, m := range pend {
		if m.DeviceID != deviceID {
			continue
		}
		pkt := model.Packet{Type: "chat", FromID: a.self.DeviceID, ToID: deviceID, Nickname: a.self.Nickname, MsgID: m.ID, Content: m.Content}
		_ = a.server.Send(deviceID, pkt)
	}
}

func (a *App) SendFileDialog() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择要发送的文件"})
}

func (a *App) GetTransfers() []model.Transfer { return a.transferList() }

func (a *App) OpenFolder(path string) error {
	if path == "" {
		path = a.self.ReceiveDir
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	// 传入完整文件路径时定位文件，否则当目录打开该目录
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		return openFileInFolder(path)
	}
	// 记录里的路径可能失效（被移动/改名）或只剩文件名：
	// 先查接收根目录（旧版本落盘位置），再递归查各联系人子目录按文件名兜底。
	if base := filepath.Base(path); base != "." && base != "" && base != string(filepath.Separator) {
		want := strings.TrimSuffix(base, ".part")
		for _, cand := range []string{
			filepath.Join(a.self.ReceiveDir, base),
			filepath.Join(a.self.ReceiveDir, want),
		} {
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				return openFileInFolder(cand)
			}
		}
		var found string
		_ = filepath.WalkDir(a.self.ReceiveDir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if d.Name() == base || d.Name() == want {
				found = p
				return filepath.SkipAll
			}
			return nil
		})
		if found != "" {
			return openFileInFolder(found)
		}
	}
	dir := path
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		dir = filepath.Dir(path)
		if _, err := os.Stat(dir); err != nil {
			dir = a.self.ReceiveDir
		}
	}
	_ = os.MkdirAll(dir, 0755)
	return openDir(dir)
}

func (a *App) PickFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择接收文件保存目录"})
}
