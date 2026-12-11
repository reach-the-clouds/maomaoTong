package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"

	"maomaotong/internal/model"
)

// Store SQLite 本地库：每台电脑一个 data.db，无服务器
type Store struct {
	db *sql.DB
}

func AppDir() (string, error) {
	if v := os.Getenv("MAOMAOTONG_HOME"); v != "" {
		return v, os.MkdirAll(v, 0o755)
	}
	base, err := os.UserConfigDir() // Win: %APPDATA% ; Linux: ~/.config
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "MaoMaoTong")
	return dir, os.MkdirAll(dir, 0o755)
}

func Open() (*Store, error) {
	dir, err := AppDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "data.db")
	// 启动备份，库损坏时可恢复
	if _, err := os.Stat(path); err == nil {
		b, _ := os.ReadFile(path)
		_ = os.WriteFile(path+".bak", b, 0o644)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS settings(k TEXT PRIMARY KEY, v TEXT)`,
		`CREATE TABLE IF NOT EXISTS devices(id TEXT PRIMARY KEY, nickname TEXT, department TEXT, ip TEXT, port INT, paired INT DEFAULT 0, last_seen TEXT)`,
		`CREATE TABLE IF NOT EXISTS messages(id INTEGER PRIMARY KEY AUTOINCREMENT, device_id TEXT, direction TEXT, type TEXT DEFAULT 'text', content TEXT, file_name TEXT, file_size INT DEFAULT 0, status TEXT, created_at TEXT)`,
		`CREATE INDEX IF NOT EXISTS idx_msg_dev ON messages(device_id, created_at)`,
		`CREATE TABLE IF NOT EXISTS transfers(id INTEGER PRIMARY KEY AUTOINCREMENT, device_id TEXT, direction TEXT, file_name TEXT, file_size INT, done_bytes INT DEFAULT 0, status TEXT, local_path TEXT, created_at TEXT)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	// 增量列（旧库升级）：重复添加报错可忽略
	for _, q := range []string{
		`ALTER TABLE devices ADD COLUMN fingerprint TEXT DEFAULT ''`,
		`ALTER TABLE transfers ADD COLUMN sha256 TEXT DEFAULT ''`,
		`ALTER TABLE transfers ADD COLUMN tid TEXT DEFAULT ''`,
		`ALTER TABLE messages ADD COLUMN transfer_id INT DEFAULT 0`,
		`CREATE INDEX IF NOT EXISTS idx_tr_tid ON transfers(tid)`,
	} {
		_, _ = s.db.Exec(q)
	}
	return nil
}

func (s *Store) getSetting(k, def string) string {
	var v string
	if err := s.db.QueryRow(`SELECT v FROM settings WHERE k=?`, k).Scan(&v); err != nil {
		return def
	}
	return v
}
func (s *Store) setSetting(k, v string) {
	_, _ = s.db.Exec(`INSERT INTO settings(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, k, v)
}

var msgSeq int64 = time.Now().UnixMilli()

func (s *Store) Settings() model.Settings {
	dir, _ := AppDir()
	recv := s.getSetting("receiveDir", filepath.Join(os.Getenv("HOME"), "Documents", "MaoMaoTong"))
	if recv == filepath.Join("", "Documents", "MaoMaoTong") {
		home, _ := os.UserHomeDir()
		recv = filepath.Join(home, "Documents", "MaoMaoTong")
	}
	_ = dir
	port := 53317
	if v := s.getSetting("port", ""); v != "" {
		var p int
		if _, err := sqlScanInt(v, &p); err == nil {
			port = p
		}
	}
	retain := 30
	if v := s.getSetting("retainDays", ""); v != "" {
		var parsed int
		if ok, err := sqlScanInt(v, &parsed); err != nil || !ok || parsed <= 0 {
			retain = 30
		} else {
			retain = parsed
		}
	}
	nickname := s.getSetting("nickname", "")
	username := s.getSetting("username", "")
	registered := s.getSetting("registered", "") == "1"
	// 老版本已填过昵称的用户视为已注册，用户名取昵称，避免重复要求注册
	if !registered && username == "" && nickname != "" && nickname != "未命名电脑" {
		username = nickname
		registered = true
	}
	if nickname == "" {
		nickname = "未命名电脑"
	}
	if username == "" {
		username = nickname
	}
	return model.Settings{
		DeviceID:    s.getSetting("deviceId", ""),
		Username:    username,
		Registered:  registered,
		Nickname:    nickname,
		Department:  s.getSetting("department", "未设置部门"),
		ReceiveDir:  recv,
		Port:        port,
		Notify:      s.getSetting("notify", "1") == "1",
		AutoStart:   s.getSetting("autoStart", "0") == "1",
		RetainDays:  retain,
		Fingerprint: s.getSetting("fingerprint", ""),
	}
}

func sqlScanInt(s string, p *int) (bool, error) {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return false, nil
		}
		n = n*10 + int(c-'0')
	}
	*p = n
	return true, nil
}

func (s *Store) SaveSettings(st model.Settings) error {
	if st.Fingerprint != "" {
		s.setSetting("fingerprint", st.Fingerprint)
	}
	if st.Username == "" {
		st.Username = st.Nickname
	}
	if st.RetainDays <= 0 {
		st.RetainDays = 30
	}
	s.setSetting("deviceId", st.DeviceID)
	s.setSetting("username", st.Username)
	if st.Registered {
		s.setSetting("registered", "1")
	} else {
		s.setSetting("registered", "0")
	}
	s.setSetting("nickname", st.Nickname)
	s.setSetting("department", st.Department)
	s.setSetting("receiveDir", st.ReceiveDir)
	s.setSetting("port", itoa(st.Port))
	if st.Notify {
		s.setSetting("notify", "1")
	} else {
		s.setSetting("notify", "0")
	}
	if st.AutoStart {
		s.setSetting("autoStart", "1")
	} else {
		s.setSetting("autoStart", "0")
	}
	s.setSetting("retainDays", itoa(st.RetainDays))
	_ = atomic.LoadInt64(&msgSeq)
	return nil
}

// CleanupOld 按保留天数删除过期聊天与传输记录（不删待发送/进行中），
// 返回被删记录对应的本地文件路径，供上层删除实体文件，避免越用越大。
func (s *Store) CleanupOld(days int) []string {
	if days <= 0 {
		return nil
	}
	cut := time.Now().AddDate(0, 0, -days).Format(time.RFC3339)
	var paths []string
	if rows, err := s.db.Query(`SELECT COALESCE(local_path,'') FROM transfers WHERE created_at < ? AND status IN ('done','rejected','failed') AND direction='in'`, cut); err == nil {
		for rows.Next() {
			var p string
			if rows.Scan(&p) == nil && p != "" {
				paths = append(paths, p)
			}
		}
		rows.Close()
	}
	_, _ = s.db.Exec(`DELETE FROM messages WHERE created_at < ? AND status NOT IN ('sending')`, cut)
	_, _ = s.db.Exec(`DELETE FROM transfers WHERE created_at < ? AND status IN ('done','rejected','failed')`, cut)
	// 同步清理 WAL 外的空闲页，让库文件不再膨胀
	_, _ = s.db.Exec(`VACUUM`)
	return paths
}

// PendingFileOffers 对方离线时等待重发的发送中文件任务
func (s *Store) PendingFileOffers(deviceID string) []model.Transfer {
	rows, err := s.db.Query(`SELECT id,device_id,direction,file_name,file_size,done_bytes,status,COALESCE(sha256,''),local_path,COALESCE(tid,''),created_at FROM transfers WHERE device_id=? AND direction='out' AND status IN ('waiting','failed') ORDER BY id ASC`, deviceID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []model.Transfer{}
	for rows.Next() {
		var t model.Transfer
		var ts string
		if err := rows.Scan(&t.ID, &t.DeviceID, &t.Direction, &t.FileName, &t.FileSize, &t.DoneBytes, &t.Status, &t.Sha256, &t.LocalPath, &t.TID, &ts); err == nil {
			t.CreatedAt, _ = time.Parse(time.RFC3339, ts)
			out = append(out, t)
		}
	}
	return out
}

// BackupTo 复制当前数据库到目标路径（先 checkpoint 合并 WAL）
func (s *Store) BackupTo(dest string) error {
	_, _ = s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	b, err := os.ReadFile(s.dbPath())
	if err != nil {
		return err
	}
	return os.WriteFile(dest, b, 0o644)
}

func (s *Store) dbPath() string {
	dir, _ := AppDir()
	return filepath.Join(dir, "data.db")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

func (s *Store) UpsertDevice(d model.Device) {
	paired := 0
	if d.Paired {
		paired = 1
	}
	_, _ = s.db.Exec(`INSERT INTO devices(id,nickname,department,ip,port,paired,last_seen) VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET nickname=excluded.nickname,department=excluded.department,ip=excluded.ip,port=excluded.port,last_seen=excluded.last_seen`,
		d.ID, d.Nickname, d.Department, d.IP, d.Port, paired, d.LastSeen.Format(time.RFC3339))
}

func (s *Store) InsertMessage(m model.Message) (int64, error) {
	r, err := s.db.Exec(`INSERT INTO messages(device_id,direction,type,content,file_name,file_size,status,created_at,transfer_id) VALUES(?,?,?,?,?,?,?,?,?)`,
		m.DeviceID, m.Direction, m.Type, m.Content, m.FileName, m.FileSize, m.Status, m.CreatedAt.Format(time.RFC3339), m.TransferID)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) UpdateMessageStatus(id int64, status string) {
	_, _ = s.db.Exec(`UPDATE messages SET status=? WHERE id=?`, status, id)
}

func (s *Store) Messages(deviceID string, limit int) ([]model.Message, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT id,device_id,direction,type,content,file_name,file_size,status,created_at,COALESCE(transfer_id,0) FROM messages WHERE device_id=? ORDER BY id DESC LIMIT ?`, deviceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Message
	for rows.Next() {
		var m model.Message
		var ts string
		if err := rows.Scan(&m.ID, &m.DeviceID, &m.Direction, &m.Type, &m.Content, &m.FileName, &m.FileSize, &m.Status, &ts, &m.TransferID); err == nil {
			m.CreatedAt, _ = time.Parse(time.RFC3339, ts)
			out = append([]model.Message{m}, out...)
		}
	}
	return out, nil
}

func (s *Store) Conversations() ([]model.Conversation, error) {
	rows, err := s.db.Query(`
		SELECT m.device_id, d.nickname, d.department, m.content, m.created_at,
		  (SELECT COUNT(*) FROM messages WHERE device_id=m.device_id AND direction='in' AND status!='read')
		FROM messages m LEFT JOIN devices d ON d.id=m.device_id
		WHERE m.id=(SELECT MAX(id) FROM messages WHERE device_id=m.device_id)
		ORDER BY m.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Conversation
	for rows.Next() {
		var c model.Conversation
		var ts string
		if err := rows.Scan(&c.DeviceID, &c.Nickname, &c.Department, &c.LastMsg, &ts, &c.Unread); err == nil {
			c.LastTime, _ = time.Parse(time.RFC3339, ts)
			out = append(out, c)
		}
	}
	if out == nil {
		out = []model.Conversation{}
	}
	return out, nil
}

func (s *Store) MarkRead(deviceID string) {
	_, _ = s.db.Exec(`UPDATE messages SET status='read' WHERE device_id=? AND direction='in'`, deviceID)
}

func (s *Store) SetPaired(deviceID, fingerprint string) {
	_, _ = s.db.Exec(`UPDATE devices SET paired=1, fingerprint=? WHERE id=?`, fingerprint, deviceID)
	_, _ = s.db.Exec(`INSERT OR IGNORE INTO devices(id,paired,fingerprint) VALUES(?,?,?)`, deviceID, 1, fingerprint)
}

// DeviceNickname 返回已保存的设备昵称（离线也能查），查不到返回 ""
func (s *Store) DeviceNickname(id string) string {
	var n string
	if err := s.db.QueryRow(`SELECT COALESCE(nickname,'') FROM devices WHERE id=?`, id).Scan(&n); err != nil {
		return ""
	}
	return n
}

// PairedFingerprint 返回已配对设备的证书指纹；未配对返回 ""
func (s *Store) PairedFingerprint(deviceID string) string {
	var fp string
	var paired int
	err := s.db.QueryRow(`SELECT fingerprint,paired FROM devices WHERE id=?`, deviceID).Scan(&fp, &paired)
	if err != nil || paired != 1 {
		return ""
	}
	return fp
}

func (s *Store) IsPaired(deviceID string) bool { return s.PairedFingerprint(deviceID) != "" }

func (s *Store) UpdateTransfer(id int64, status string, done int64, localPath string) {
	if localPath != "" {
		_, _ = s.db.Exec(`UPDATE transfers SET status=?,done_bytes=?,local_path=? WHERE id=?`, status, done, localPath, id)
	} else {
		_, _ = s.db.Exec(`UPDATE transfers SET status=?,done_bytes=? WHERE id=?`, status, done, id)
	}
}

func (s *Store) TransferByTID(tid string) (model.Transfer, bool) {
	var t model.Transfer
	var ts string
	err := s.db.QueryRow(`SELECT id,device_id,direction,file_name,file_size,done_bytes,status,COALESCE(sha256,''),local_path,COALESCE(tid,''),created_at FROM transfers WHERE tid=? ORDER BY id DESC LIMIT 1`, tid).
		Scan(&t.ID, &t.DeviceID, &t.Direction, &t.FileName, &t.FileSize, &t.DoneBytes, &t.Status, &t.Sha256, &t.LocalPath, &t.TID, &ts)
	if err != nil {
		return t, false
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339, ts)
	return t, true
}

func (s *Store) UpdateMessageStatusByTransfer(transferID int64, status string) {
	_, _ = s.db.Exec(`UPDATE messages SET status=? WHERE transfer_id=?`, status, transferID)
}

func (s *Store) InsertTransfer(t model.Transfer) (int64, error) {
	r, err := s.db.Exec(`INSERT INTO transfers(device_id,direction,file_name,file_size,done_bytes,status,sha256,local_path,tid,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		t.DeviceID, t.Direction, t.FileName, t.FileSize, t.DoneBytes, t.Status, t.Sha256, t.LocalPath, t.TID, t.CreatedAt.Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) Transfers() ([]model.Transfer, error) {
	rows, err := s.db.Query(`SELECT id,device_id,direction,file_name,file_size,done_bytes,status,local_path,created_at,COALESCE(sha256,''),COALESCE(tid,'') FROM transfers ORDER BY id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Transfer{}
	for rows.Next() {
		var t model.Transfer
		var ts string
		if err := rows.Scan(&t.ID, &t.DeviceID, &t.Direction, &t.FileName, &t.FileSize, &t.DoneBytes, &t.Status, &t.LocalPath, &ts, &t.Sha256, &t.TID); err == nil {
			t.CreatedAt, _ = time.Parse(time.RFC3339, ts)
			out = append(out, t)
		}
	}
	return out, nil
}

func (s *Store) PendingMessages() ([]model.Message, error) {
	rows, err := s.db.Query(`SELECT id,device_id,content FROM messages WHERE direction='out' AND status='sending'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Message{}
	for rows.Next() {
		var m model.Message
		_ = rows.Scan(&m.ID, &m.DeviceID, &m.Content)
		out = append(out, m)
	}
	return out, nil
}
