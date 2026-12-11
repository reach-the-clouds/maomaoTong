import type { Conversation, Device, Message, Settings, Transfer } from './types'

// 前端唯一后端接口层：所有 window.go.main.App.* 调用都收敛在此，组件不直接碰后端

// Wails 绑定在 window.go.main.App.* ；浏览器预览时用演示数据兜底，方便先看界面
const backend = () => (window as any)?.go?.main?.App as any | undefined
const events = () => (window as any)?.runtime?.EventsOn as
  | ((name: string, cb: (data: any) => void) => void)
  | undefined

const demoSettings: Settings = {
  deviceId: 'demo-self',
  username: '我（演示）',
  registered: true,
  nickname: '我（演示）',
  department: '技术部',
  receiveDir: 'C:\\Users\\demo\\Documents\\MaoMaoTong',
  port: 53317,
  autoStart: false,
  notify: true,
  retainDays: 30,
}

const demoDevices: Device[] = [
  { id: 'demo-1', nickname: '张三', department: '销售部', ip: '192.168.1.101', port: 53317, online: true, paired: true, lastSeen: new Date().toISOString() },
  { id: 'demo-2', nickname: '李四', department: '技术部', ip: '192.168.1.102', port: 53317, online: true, paired: false, lastSeen: new Date().toISOString() },
  { id: 'demo-3', nickname: '王五', department: '行政部', ip: '192.168.1.103', port: 53317, online: false, paired: false, lastSeen: new Date().toISOString() },
]

const demoMessages: Record<string, Message[]> = {
  'demo-1': [
    { id: 1, deviceId: 'demo-1', direction: 'in', type: 'text', content: '在吗？报表发我一下', status: 'read', createdAt: new Date(Date.now() - 60000).toISOString() },
    { id: 2, deviceId: 'demo-1', direction: 'out', type: 'text', content: '在的，马上发你', status: 'delivered', createdAt: new Date().toISOString() },
  ],
}

export const api = {
  async getSettings(): Promise<Settings> {
    const b = backend()
    return b ? await b.GetSettings() : { ...demoSettings }
  },
  async saveSettings(s: Settings) {
    const b = backend()
    if (b) await b.SaveSettings(s)
  },
  async register(username: string, department: string) {
    const b = backend()
    if (b) await b.Register(username, department)
  },
  async getDevices(): Promise<Device[]> {
    const b = backend()
    return b ? await b.GetDevices() : [...demoDevices]
  },
  async getConversations(): Promise<Conversation[]> {
    const b = backend()
    if (b) return await b.GetConversations()
    return demoDevices.map((d, i) => ({
      deviceId: d.id,
      nickname: d.nickname,
      department: d.department,
      online: d.online,
      paired: d.paired,
      ip: d.ip,
      port: d.port,
      lastMsg: demoMessages[d.id]?.[demoMessages[d.id]!.length - 1]?.content ?? '',
      lastTime: new Date().toISOString(),
      unread: i === 0 ? 1 : 0,
    }))
  },
  async getMessages(deviceId: string): Promise<Message[]> {
    const b = backend()
    return b ? await b.GetMessages(deviceId) : [...(demoMessages[deviceId] ?? [])]
  },
  async sendText(deviceId: string, content: string): Promise<Message> {
    const b = backend()
    if (b) return await b.SendText(deviceId, content)
    const m: Message = {
      id: Date.now(),
      deviceId,
      direction: 'out',
      type: 'text',
      content,
      status: 'delivered',
      createdAt: new Date().toISOString(),
    }
    ;(demoMessages[deviceId] ??= []).push(m)
    return m
  },
  async sendFileDialog(): Promise<string> {
    const b = backend()
    return b ? await b.SendFileDialog() : ''
  },
  async pickFolder(): Promise<string> {
    const b = backend()
    return b ? await b.PickFolder() : ''
  },
  async getTransfers(): Promise<Transfer[]> {
    const b = backend()
    if (b) return await b.GetTransfers()
    return [
      { id: 1, deviceId: 'demo-1', direction: 'out', fileName: '报表.xlsx', fileSize: 1048576, doneBytes: 1048576, status: 'done', localPath: '', createdAt: new Date().toISOString() },
    ]
  },
  async openFolder(path: string) {
    const b = backend()
    if (b) await b.OpenFolder(path)
  },
  async requestPair(deviceId: string): Promise<string> {
    const b = backend()
    return b ? await b.RequestPair(deviceId) : '123456'
  },
  async confirmPair(deviceId: string) {
    const b = backend()
    if (b) await b.ConfirmPair(deviceId)
  },
  async sendFile(deviceId: string, path: string): Promise<Transfer> {
    const b = backend()
    if (b) return await b.SendFile(deviceId, path)
    return { id: Date.now(), deviceId, direction: 'out', fileName: path.split(/[\\/]/).pop() || path, fileSize: 0, doneBytes: 0, status: 'waiting', localPath: path, createdAt: new Date().toISOString() }
  },
  async acceptFile(tid: string) {
    const b = backend()
    if (b) await b.AcceptFile(tid)
  },
  async rejectFile(tid: string) {
    const b = backend()
    if (b) await b.RejectFile(tid)
  },
  async pauseTransfer(id: number) {
    const b = backend()
    if (b) await b.PauseTransfer(id)
  },
  async resumeTransfer(id: number) {
    const b = backend()
    if (b) await b.ResumeTransfer(id)
  },
  async cancelTransfer(id: number) {
    const b = backend()
    if (b) await b.CancelTransfer(id)
  },
  async backupDatabase(): Promise<string> {
    const b = backend()
    return b ? await b.BackupDatabase() : ''
  },
  onFileDrop(cb: (paths: string[]) => void) {
    const rt = (window as any)?.runtime
    if (rt?.OnFileDrop) rt.OnFileDrop((_x: number, _y: number, paths: string[]) => cb(paths || []), false)
  },
  onEvent(name: string, cb: (data: any) => void) {
    const on = events()
    if (on) on(name, cb)
  },
}
