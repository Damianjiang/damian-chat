import type { Message, Poll, Solitaire } from '@/types'

import { type HubConnection, HubConnectionBuilder } from '@microsoft/signalr'
import { getAccessToken } from './api'

export interface ChatHubEvents {
  onNewMessage: (message: Message) => void
  onMarkRead: (conversationId: string, userId: string) => void
  onPresence: (userId: string, online: boolean) => void
  onPresenceSnapshot?: (snapshot: Record<string, boolean>) => void
  onCatchup: () => void

  onNoticeConfirmed: (
    groupId: string,
    payload: { userId: string, nickname: string, confirmedAt: string, confirmed: number, total: number, owner: string },
  ) => void

  onMessageDeleted: (conversationId: string, messageId: string) => void

  onSystemNoticeUpdated?: (message: Message) => void

  onMessagesCleared: (conversationId: string) => void

  onNoticeUpdated: (groupId: string, payload: { version: string, editor: string }) => void

  onTyping?: (conversationId: string, userId: string, at: string) => void

  onPollUpdated?: (conversationId: string, poll: Poll) => void

  onSolitaireUpdated?: (conversationId: string, solitaire: Solitaire) => void

  onFriendRequested?: (payload: { id: string, from: { id: string, nickname: string }, message: string }) => void

  onForceLogout?: (sid: string) => void

  onAccountSecurity?: (payload: { type: string, device?: string, ip?: string, email?: string, time?: string }) => void
}

let connection: HubConnection | null = null
let stoppedByUser = false
let retryTimer: ReturnType<typeof setTimeout> | null = null

const RETRY_DELAYS = [1000, 3000, 10_000, 30_000, 60_000]

function build (events: ChatHubEvents): HubConnection {
  const conn = new HubConnectionBuilder()
    .withUrl('/hubs/chat', {
      accessTokenFactory: () => getAccessToken(),
    })
    .withAutomaticReconnect([0, 1000, 3000, 10_000, 30_000])
    .build()

  conn.on('NewMessage', m => events.onNewMessage(m as Message))
  conn.on('MarkRead', (conversationId, userId) => events.onMarkRead(conversationId, userId))
  conn.on('Presence', (userId, online) => events.onPresence(userId, online))
  conn.on('PresenceSnapshot', (snapshot) => {
    if (snapshot && typeof snapshot === 'object') {
      events.onPresenceSnapshot?.(snapshot as Record<string, boolean>)
    }
  })
  conn.on('NoticeConfirmed', (groupId, payload) => events.onNoticeConfirmed(groupId, payload))
  conn.on('MessageDeleted', (conversationId, messageId) => events.onMessageDeleted(conversationId, messageId))
  conn.on('SystemNoticeUpdated', m => events.onSystemNoticeUpdated?.(m as Message))
  conn.on('MessagesCleared', conversationId => events.onMessagesCleared(conversationId))
  conn.on('NoticeUpdated', (groupId, payload) => events.onNoticeUpdated(groupId, payload))
  conn.on('Typing', (conversationId, userId, at) => events.onTyping?.(conversationId, userId, at))
  conn.on('PollUpdated', (conversationId, poll) => events.onPollUpdated?.(conversationId, poll as Poll))
  conn.on('SolitaireUpdated', (conversationId, solitaire) => events.onSolitaireUpdated?.(conversationId, solitaire as Solitaire))
  conn.on('FriendRequested', payload => events.onFriendRequested?.(payload as { id: string, from: { id: string, nickname: string }, message: string }))
  conn.on('ForceLogout', sid => events.onForceLogout?.(String(sid ?? '')))
  conn.on('AccountSecurity', payload => events.onAccountSecurity?.(payload as { type: string, device?: string, ip?: string, email?: string, time?: string }))

  // 自动重连（普通闪断）成功恢复后，同样要补偿离线窗口内错过的消息：用户停页面期间断线几秒 → 新消息静默丢失（未读不涨），只能靠切窗口兜底。
  conn.onreconnected(() => {
    if (connection === conn) events.onCatchup()
  })

  // 自动重连耗尽后 onclose 触发 —— 手动兜底重启（保持会话不断线）
  conn.onclose(error => {
    if (stoppedByUser || connection !== conn) {
      return
    }
    console.warn('[signalr] connection closed, will restart', error)
    void startWithRetry(conn, events, 0)
  })

  return conn
}

async function startWithRetry (conn: HubConnection, events: ChatHubEvents, attempt: number): Promise<void> {
  try {
    await conn.start()

    events.onCatchup()
  } catch (error: unknown) {
    if (stoppedByUser || connection !== conn) {
      return
    }
    const delay = RETRY_DELAYS[Math.min(attempt, RETRY_DELAYS.length - 1)]
    console.warn(`[signalr] start failed (attempt ${attempt + 1}), retry in ${delay}ms`, error)
    await new Promise<void>(resolve => {
      retryTimer = setTimeout(resolve, delay)
    })
    if (stoppedByUser || connection !== conn) {
      return
    }
    return startWithRetry(conn, events, attempt + 1)
  }
}

export async function createChatConnection (events: ChatHubEvents): Promise<HubConnection> {
  stoppedByUser = false
  if (retryTimer) {
    clearTimeout(retryTimer)
    retryTimer = null
  }
  if (connection) {
    await connection.stop().catch(() => {})
  }
  const conn = build(events)
  connection = conn
  await startWithRetry(conn, events, 0)
  return conn
}

export function stopChatConnection () {
  stoppedByUser = true
  if (retryTimer) {
    clearTimeout(retryTimer)
    retryTimer = null
  }
  connection?.stop().catch(() => {})
  connection = null
}

export async function sendTyping (conversationId: string) {
  const conn = connection
  if (!conn || conn.state !== 'Connected') return
  await conn.invoke('SendTyping', conversationId).catch(() => {})
}
