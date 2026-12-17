export type MessageType = 'text' | 'image' | 'voice' | 'file' | 'sticker' | 'quote' | 'system' | 'pat' | 'poll' | 'forward' | 'solitaire'

export interface SolitaireEntry {
  userId: string
  nickname: string
  note: string
  at: string
}

export interface Solitaire {
  id: string
  title: string
  note: string
  createdBy: string
  createdAt: string
  closed: boolean
  entries: SolitaireEntry[]
}

export interface Poll {
  id: string
  title: string
  options: { text: string, userIds: string[] }[]
  multi: boolean
  closed: boolean
  createdBy: string
  createdAt: string
}

export interface User {
  id: string
  phone: string
  nickname: string
  avatar: string
  wxId?: string

  email?: string

  wxIdCustom?: boolean
  wxIdPrompted?: boolean

  wxIdChangedAt?: string
  signature: string
  region: string
  gender: 'unknown' | 'male' | 'female'
  remark?: string
  online?: boolean
  privacy?: Record<string, boolean>
  banned?: boolean
  isBot?: boolean
}

export interface Contact {
  id: string
  user: User
  firstLetter: string
  groups: string[]
  remark?: string
  blocked?: boolean
}

export interface Message {
  id: string
  conversationId: string
  senderId: string
  type: MessageType
  content: string
  imageId?: string
  voiceSeconds?: number
  fileName?: string
  fileSize?: number
  stickerEmoji?: string
  quote?: { senderName: string, text: string }
  quoteJson?: string

  forwardJson?: string

  pat?: boolean

  publisher?: string

  patTarget?: string
  recalled?: boolean
  createdAt: string

  localKey?: string

  clientMsgId?: string

  pending?: boolean

  failed?: boolean
}

export interface Conversation {
  id: string
  kind: 'private' | 'group' | 'system'
  title: string
  avatar: string
  memberId: string
  lastMessage?: Message
  lastAt?: string
  unread: number
  pinned: boolean
  muted: boolean

  folded?: boolean

  hidden?: boolean
}

export const SYSTEM_CONV_ID = 'sys-notifications'

export interface Group {
  id: string
  name: string
  avatar: string
  notice: string
  ownerId: string
  members: GroupMember[]
  createdFromMe?: boolean

  noticeReadByMe?: number

  noticeReadCount?: number

  noticeTotal?: number

  joinPolicy?: 'open' | 'approve' | 'question' | 'none'

  joinQuestion?: string

  joinAnswer?: string

  muteAll?: boolean

  joinPending?: number
}

export interface GroupMember {
  userId: string
  nickname: string
  avatar: string
  role: 'owner' | 'admin' | 'member'
  muted?: boolean

  mutedUntil?: string

  groupNick?: string

  title?: string
}

export interface Moment {
  id: string
  author?: User
  text: string
  images: string[]
  scope: 'all' | 'friends' | 'private'
  likes: { userId: string, nickname: string }[]
  comments: MomentComment[]
  createdAt: string
}

export interface MomentComment {
  id: string
  userId: string
  nickname: string
  text: string
  createdAt: string
}

export interface AuthTokens {
  accessToken: string
  refreshToken: string
  expiresIn: number
}

export interface FriendRequest {
  id: string
  from: User
  message: string
  status: 'pending' | 'accepted' | 'rejected'
  createdAt: string
}
