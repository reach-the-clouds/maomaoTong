export interface Settings {
  deviceId: string
  username: string
  registered: boolean
  nickname: string
  department: string
  receiveDir: string
  port: number
  autoStart: boolean
  notify: boolean
  retainDays: number
  fingerprint?: string
}

export interface PairRequest {
  deviceId: string
  nickname: string
  code: string
  outgoing: boolean
}

export interface FileOffer {
  tid: string
  deviceId: string
  nickname: string
  fileName: string
  fileSize: number
}

export interface Device {
  id: string
  nickname: string
  department: string
  ip: string
  port: number
  online: boolean
  paired: boolean
  fingerprint?: string
  lastSeen: string
}

export interface Conversation {
  deviceId: string
  nickname: string
  department: string
  online: boolean
  paired: boolean
  ip?: string
  port?: number
  lastMsg: string
  lastTime: string
  unread: number
}

export interface Message {
  id: number
  deviceId: string
  direction: 'out' | 'in' | string
  type: string
  content: string
  fileName?: string
  fileSize?: number
  transferId?: number
  tid?: string
  status: string
  createdAt: string
}

export interface Transfer {
  id: number
  deviceId: string
  direction: string
  fileName: string
  fileSize: number
  doneBytes: number
  status: string
  sha256?: string
  localPath: string
  tid?: string
  createdAt: string
}
