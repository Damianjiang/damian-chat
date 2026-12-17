import { createChatConnection, stopChatConnection } from '@/lib/signalr'
import { useAuthStore } from '@/stores/auth'
import { useConversationsStore } from '@/stores/conversations'
import { usePollsStore } from '@/stores/polls'
import { useSolitairesStore } from '@/stores/solitaires'
import { useContactsStore } from '@/stores/contacts'
import { clearTokens } from '@/lib/api'
import { showSecurityAlert } from '@/lib/securityAlert'
import { SYSTEM_CONV_ID } from '@/types'
let started = false

type NoticeConfirmedPayload = {
  userId: string
  nickname: string
  confirmedAt: string
  confirmed: number
  total: number
  owner: string
}

export function initRealtime () {
  if (started) {
    return
  }
  started = true
  const store = useConversationsStore()

  createChatConnection({
    onNewMessage: m => store.applyIncoming(m),

    onMarkRead: (conversationId, userId) => {
      if (userId && userId === useAuthStore().user?.id) {
        store.markRead(conversationId)
      }
    },
    onPresence: (userId, online) => store.setPresence(userId, online),
    onPresenceSnapshot: snapshot => store.setPresenceSnapshot(snapshot),
    // 删除/清空的多端同步：服务端广播后，其它端内存 + 本地 IDB 缓存立即移除，否则被删消息会从 IDB 回填「刷回来」（切走再切回 / 刷新 / 断线重连场景）。
    onMessageDeleted: (conversationId, messageId) => {
      store.removeMessage(conversationId, messageId)

      if (conversationId === SYSTEM_CONV_ID) {
        void store.loadSessions().catch(() => {})
      }
    },
    onSystemNoticeUpdated: m => store.applySystemNoticeUpdated(m),
    onMessagesCleared: conversationId => store.clearConversationLocal(conversationId),
    onNoticeConfirmed: (groupId, payload: NoticeConfirmedPayload) => {

      store.applyNoticeConfirmed(groupId, payload)
    },
    onNoticeUpdated: (groupId, _payload) => {

      store.applyNoticeUpdated(groupId)
    },
    onTyping: (conversationId, userId) => {

      store.applyTyping(conversationId, userId, useAuthStore().user?.id ?? '')
    },
    onPollUpdated: (conversationId, poll) => {

      usePollsStore().applyUpdated(conversationId, poll)
    },
    onSolitaireUpdated: (conversationId, solitaire) => {

      useSolitairesStore().applyUpdated(conversationId, solitaire)
    },
    onFriendRequested: payload => {
      const contacts = useContactsStore()
      contacts.loadRequests().catch(() => {})

      contacts.applyIncomingRequest(payload)
    },
    onForceLogout: () => {

      clearTokens()
      window.location.href = '/login'
    },
    onAccountSecurity: payload => {
      // 账号安全提醒（新设备登录/换绑邮箱）：全局弹窗，盗号本人第一时间发现
      showSecurityAlert(payload)
    },
    onCatchup: async () => {

      await store.loadSessions()
      if (store.activeId) {
        await store.loadHistory(store.activeId)
      }
    },
  }).catch(() => {
    // 建连失败（内部已带退避重试，重试期间 promise 未决）：只有彻底放弃才走到这里 —— 回滚标志，允许下次登录/路由触发重连
    started = false
  })
}

export function stopRealtime () {
  stopChatConnection()
  started = false
}
