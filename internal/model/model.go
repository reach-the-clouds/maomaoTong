package model

import "time"

// Settings 本机设置，存 settings 表
type Settings struct {
	DeviceID   string `json:"deviceId"`
	// Username 本机注册用户名（与 Nickname 同值，注册后作为界面显示名与收件文件夹名）
	Username   string `json:"username"`
	Registered bool   `json:"registered"`
	Nickname   string `json:"nickname"`
	Department string `json:"department"`
	ReceiveDir string `json:"receiveDir"`
	Port       int    `json:"port"`
	AutoStart  bool   `json:"autoStart"`
	Notify     bool   `json:"notify"`
	RetainDays int    `json:"retainDays"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

// Device 通过广播发现的设备（内存实时列表 + devices 表历史）
type Device struct {
	ID           string    `json:"id"`
	Nickname     string    `json:"nickname"`
	Department   string    `json:"department"`
	IP           string    `json:"ip"`
	Port         int       `json:"port"`
	Online       bool      `json:"online"`
	Paired       bool      `json:"paired"`
	Fingerprint  string    `json:"fingerprint,omitempty"`
	LastSeen     time.Time `json:"lastSeen"`
}

// Conversation 会话（左侧联系人列表：会话与附近设备已合并）
type Conversation struct {
	DeviceID   string    `json:"deviceId"`
	Nickname   string    `json:"nickname"`
	Department string    `json:"department"`
	Online     bool      `json:"online"`
	Paired     bool      `json:"paired"`
	IP         string    `json:"ip,omitempty"`
	Port       int       `json:"port,omitempty"`
	LastMsg    string    `json:"lastMsg"`
	LastTime   time.Time `json:"lastTime"`
	Unread     int       `json:"unread"`
}

// PairRequest 配对码弹窗数据（发给前端）
type PairRequest struct {
	DeviceID string `json:"deviceId"`
	Nickname string `json:"nickname"`
	Code     string `json:"code"`
	Outgoing bool   `json:"outgoing"` // true=我发起的，显示给本机核对
}

// FileOffer 文件接收确认弹窗数据（发给前端）
type FileOffer struct {
	TID      string `json:"tid"`
	DeviceID string `json:"deviceId"`
	Nickname string `json:"nickname"`
	FileName string `json:"fileName"`
	FileSize int64  `json:"fileSize"`
}

// Message 聊天消息
type Message struct {
	ID        int64     `json:"id"`
	DeviceID  string    `json:"deviceId"`  // 对方设备ID
	Direction string    `json:"direction"` // out 发出 / in 收到
	Type      string    `json:"type"`      // text / file
	Content   string    `json:"content"`
	FileName  string    `json:"fileName,omitempty"`
	FileSize  int64     `json:"fileSize,omitempty"`
	TransferID int64    `json:"transferId,omitempty"`
	TID        string   `json:"tid,omitempty"`
	Status    string    `json:"status"` // sending/sent/delivered/failed/accepted
	CreatedAt time.Time `json:"createdAt"`
}

// Transfer 文件传输任务
type Transfer struct {
	ID        int64     `json:"id"`
	DeviceID  string    `json:"deviceId"`
	Direction string    `json:"direction"` // out/in
	FileName  string    `json:"fileName"`
	FileSize  int64     `json:"fileSize"`
	DoneBytes int64     `json:"doneBytes"`
	Status    string    `json:"status"` // waiting/sending/paused/done/failed/rejected
	Sha256    string    `json:"sha256,omitempty"`
	LocalPath string    `json:"localPath"`
	TID       string    `json:"tid,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// Packet 网络数据包（TCP 长连接 / UDP 广播共用 JSON 结构）
type Packet struct {
	Type       string `json:"type"` // hello/chat/file_offer/file_accept/file_reject/ping/pong/ack
	FromID     string `json:"fromId"`
	ToID       string `json:"toId,omitempty"`
	Nickname   string `json:"nickname,omitempty"`
	Department string `json:"department,omitempty"`
	Port       int    `json:"port,omitempty"`
	MsgID      int64  `json:"msgId,omitempty"`
	Content    string `json:"content,omitempty"`
	FileName   string `json:"fileName,omitempty"`
	FileSize   int64  `json:"fileSize,omitempty"`
	Sha256     string `json:"sha256,omitempty"`
	PairCode   string `json:"pairCode,omitempty"`
	TransferID int64  `json:"transferId,omitempty"`
	TID        string `json:"tid,omitempty"` // 全局传输ID（两边一致）
	Fingerprint string `json:"fingerprint,omitempty"`
	Offset     int64  `json:"offset,omitempty"`
	DoneBytes  int64  `json:"doneBytes,omitempty"`
	Data       string `json:"data,omitempty"` // 文件分片 base64
	Error      string `json:"error,omitempty"`
}
