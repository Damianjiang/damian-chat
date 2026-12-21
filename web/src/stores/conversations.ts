import type { Conversation, Message } from '@/types'
import { SYSTEM_CONV_ID } from '@/types'

import { defineStore } from 'pinia'
import { api } from '@/lib/api'
import { idbClearMessages, idbCountMessages, idbGetMessages, idbPutMessages, idbRemoveMessage } from '@/lib/idb'
import { notifyIncomingMessage } from '@/lib/browserNotify'
import { t } from '@/lib/i18n'
import { isLowPerf } from '@/lib/perf'
import { useAuthStore } from '@/stores/auth'

const msgWriteTimers: Record<string, ReturnType<typeof setTimeout>> = {}
function scheduleMessagePersist (conversationId: string) {
  clearTimeout(msgWriteTimers[conversationId])
  msgWriteTimers[conversationId] = setTimeout(() => {
    delete msgWriteTimers[conversationId]
    const store = useConversationsStore()
    const list = store.messagesByConv[conversationId]
    if (list && list.length > 0) {

      const settled = list.filter(m => !m.pending && !m.failed).slice(-500)
      if (settled.length > 0) {
        void idbPutMessages(conversationId, settled).catch(() => {})
      }
    }
  }, 400)
}

async function clearConversationCache () {
  for (const k of Object.keys(msgWriteTimers)) {
    clearTimeout(msgWriteTimers[k])
  }
  for (const k of Object.keys(msgWriteTimers)) {
    delete msgWriteTimers[k]
  }
  await idbClearMessages()
  // 同步清空内存中的消息缓存
  try {
    const store = useConversationsStore()
    store.messagesByConv = {}
    store.historyHasMore = {}
    store.noticeConfirmed = {}
    store.typingBy = {}
  } catch {  }
}

async function conversationCacheSize (): Promise<number> {
  return idbCountMessages()
}

export { clearConversationCache, conversationCacheSize }

const readTimers: Record<string, ReturnType<typeof setTimeout>> = {}
function scheduleReadSync (conversationId: string, fn: () => void) {
  clearTimeout(readTimers[conversationId])
  readTimers[conversationId] = setTimeout(() => {
    delete readTimers[conversationId]
    fn()
  }, 500)
}

const readSyncs = new Map<string, Promise<void>>()
function syncReadNow (conversationId: string): Promise<void> {
  const prev = readSyncs.get(conversationId) ?? Promise.resolve()
  let p!: Promise<void>
  p = prev.catch(() => {}).then(() =>
    api.put(`/conversations/${conversationId}`, { read: true }).then(() => undefined),
  ).catch(() => {}).finally(() => {
    if (readSyncs.get(conversationId) === p) readSyncs.delete(conversationId)
  })
  readSyncs.set(conversationId, p)
  return p
}

const TMP_PREFIX = 'tmp-'

function makeLocalKey () {
  return `${TMP_PREFIX}${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`
}

function settlePending (list: Message[], incoming: Message): boolean {

  if (incoming.clientMsgId) {

    let i = list.findIndex(m => !!m.pending && m.localKey === incoming.clientMsgId)

    if (i < 0) i = list.findIndex(m => m.clientMsgId === incoming.clientMsgId)
    const target = at(list, i)
    if (target) {
      replaceAt(list, i, { ...incoming, localKey: target.localKey ?? incoming.clientMsgId })
      return true
    }
  }
  const i = list.findIndex(m =>
    !!m.pending
    && m.senderId === incoming.senderId
    && m.type === incoming.type
    && (m.content ?? '') === (incoming.content ?? '')
    && (m.imageId ?? '') === (incoming.imageId ?? '')
    && (m.fileName ?? '') === (incoming.fileName ?? '')
    && (m.patTarget ?? '') === (incoming.patTarget ?? ''))
  const target = at(list, i)
  if (!target) {
    return false
  }
  replaceAt(list, i, { ...incoming, localKey: target.localKey })
  return true
}

function at (list: Message[], i: number): Message | null {
  return i >= 0 ? list[i] ?? null : null
}

function replaceAt (list: Message[], i: number, next: Message): void {
  if (i >= 0 && i < list.length) {
    list[i] = next
  }
}

export const useConversationsStore = defineStore('conversations', {
  state: () => ({
    sessions: [] as Conversation[],
    activeId: null as string | null,
    messagesByConv: {} as Record<string, Message[]>,
    presence: {} as Record<string, boolean>,
    historyLoading: false,
    historyHasMore: {} as Record<string, boolean>,

    noticeConfirmed: {} as Record<string, { last: { nickname: string, at: string }, confirmed: number, total: number }>,

    noticeVersion: {} as Record<string, number>,

    cacheLoaded: {} as Record<string, boolean>,

    typingBy: {} as Record<string, { userId: string, at: number }>,
  }),
  getters: {
    activeSession: state => state.sessions.find(s => s.id === state.activeId) ?? null,
    activeMessages: state => (state.activeId ? state.messagesByConv[state.activeId] ?? [] : []),
  },
  actions: {
    async loadSessions () {
      // 等待进行中的已读同步落库（最多 1.5 秒，弱网不阻塞页面），避免刷新会话列表时把服务端尚未处理完的旧未读数带回来
      const pendingReads = [...readSyncs.values()]
      if (pendingReads.length > 0) {
        await Promise.race([
          Promise.allSettled(pendingReads),
          new Promise(resolve => setTimeout(resolve, 1500)),
        ])
      }
      const res = await api.get('/conversations')
      const visible = typeof document === 'undefined' || document.visibilityState === 'visible'
      const data: Conversation[] = Array.isArray(res.data) ? res.data : []
      for (const s of data) {

        if (readSyncs.has(s.id) || (this.activeId === s.id && visible)) {
          s.unread = 0
        }
      }
      this.sessions = data
    },

    removeMessage (conversationId: string, messageId: string) {
      const list = this.messagesByConv[conversationId]
      if (list) {
        const i = list.findIndex(m => m.id === messageId)
        if (i !== -1) list.splice(i, 1)
      }
      const s = this.sessions.find(x => x.id === conversationId)

      if (s && s.lastMessage?.id === messageId) {
        const rest = list && list.length > 0 ? list[list.length - 1] : undefined
        s.lastMessage = rest
        s.lastAt = rest?.createdAt
        if (s.unread > 0) s.unread = Math.max(0, s.unread - 1)
      }
      // 只精准删这一条 IDB 缓存（不能整段重写：跨设备接收端可能从没打开过该会话，整段重写会把对方该会话的缓存全清光）。
      void idbRemoveMessage(messageId).catch(() => {})
      // 同时把待执行的整段去抖写也撤掉，避免 400ms 后把刚删的又写回 IDB
      clearTimeout(msgWriteTimers[conversationId])
    },

    applySystemNoticeUpdated (message: Message) {
      const list = this.messagesByConv[message.conversationId]
      if (list) {
        const i = list.findIndex(m => m.id === message.id)
        if (i !== -1) {
          const prev = at(list, i)
          if (prev) {
            replaceAt(list, i, prev.localKey ? { ...message, localKey: prev.localKey } : message)
            scheduleMessagePersist(message.conversationId)
          }
        }
      }
      const s = this.sessions.find(x => x.id === message.conversationId)
      if (s?.lastMessage?.id === message.id) {
        s.lastMessage = message
      }
    },

    clearConversationLocal (conversationId: string) {
      this.messagesByConv[conversationId] = []
      this.historyHasMore[conversationId] = false
      const s = this.sessions.find(x => x.id === conversationId)
      if (s) {
        s.lastMessage = undefined
        s.lastAt = undefined
        s.unread = 0
      }
      void idbPutMessages(conversationId, []).catch(() => {})

      clearTimeout(msgWriteTimers[conversationId])
      delete msgWriteTimers[conversationId]
    },

    applyIncoming (message: Message) {
      const list = this.messagesByConv[message.conversationId] ??= []
      const idx = list.findIndex(m => m.id === message.id)
      let incomingFresh = false
      if (idx !== -1) {

        const prev = at(list, idx)
        if (prev) {
          list[idx] = prev.localKey ? { ...message, localKey: prev.localKey } : message
          // 状态更新（撤回等）同样落 IDB：否则刷新后缓存回填的是撤回前内容（消息"复活"）
          scheduleMessagePersist(message.conversationId)
        }
      } else if (!settlePending(list, message)) {

        // 按时间插入：断线重连补发的消息时间可能早于末尾，直接 push 会让历史位置错乱
        let pos = list.length
        while (pos > 0 && (list[pos - 1]!.createdAt ?? '') > (message.createdAt ?? '')) pos--
        list.splice(pos, 0, message)
        // 内存上限：单会话最多 500 条（更早的按需加载）
        if (list.length > 500) {
          list.splice(0, list.length - 500)
        }

        scheduleMessagePersist(message.conversationId)
        incomingFresh = true
      }
      const s = this.sessions.find(x => x.id === message.conversationId)
      if (s) {

        if (s.kind === 'system' || message.conversationId === SYSTEM_CONV_ID) {
          s.kind = 'system'
          s.hidden = false
          s.muted = false
        }

        if (!s.lastAt || message.createdAt >= s.lastAt) {
          s.lastMessage = message
          s.lastAt = message.createdAt
        }

        const meId = useAuthStore().user?.id
        if (message.senderId === meId) {
          return
        }

        const visible = typeof document === 'undefined' || document.visibilityState === 'visible'
        const viewing = this.activeId === message.conversationId && visible

        if (incomingFresh && !viewing && !s?.muted) {
          notifyIncomingMessage(message, s?.kind === 'system' ? t('sys.notice.title') : (s?.title || ''))
        }
        if (viewing) {
          // 正开着且可见：本地红点不加，且必须把「已读」同步到服务端，
          s.unread = 0
          scheduleReadSync(message.conversationId, () => {
            void syncReadNow(message.conversationId)
          })
        } else {
          s.unread++
        }
      }
    },

    leaveConversation (id?: string) {
      if (!id || this.activeId === id) this.activeId = ''
    },

    async openConversation (id: string, opts: { silent?: boolean } = {}) {
      if (!opts.silent) {
        this.activeId = id
        this.messagesByConv[id] ??= []

        if (!this.cacheLoaded[id]) {
          this.cacheLoaded[id] = true
          try {
            const cached = await idbGetMessages(id)
            const fresh = cached.filter(m => !m.pending && !m.failed).slice(-500)
            if (fresh.length > 0) {
              const cur = this.messagesByConv[id] ?? []
              const seen = new Set(cur.map(m => m.id))
              const merged = [...fresh.filter(m => !seen.has(m.id)), ...cur].slice(-500)
              // 实时消息可能晚于缓存到达但时间更早，合并后统一按时间升序，避免历史位置错乱
              merged.sort((a, b) => (a.createdAt ?? '').localeCompare(b.createdAt ?? ''))
              this.messagesByConv[id] = merged
              this.historyHasMore[id] = cached.length >= 500 || (this.historyHasMore[id] ?? false)
            }
          } catch {  }
        }
        // loadHistory 自带 id 去重（已收到的不重复入列），是幂等的安全补拉。失败不阻塞后续已读同步（弱网 20s 超时时不能让红点永远清不掉）。
        try {
          await this.loadHistory(id)
        } catch {  }
      }
      const s = this.sessions.find(x => x.id === id)
      if (s) {
        if (s.unread > 0) s.unread = 0
        // 无论本地是否已为 0 都同步一次：多端/刷新竞态下服务端可能仍有未读，避免返回首页后红点复活
        await syncReadNow(id)
      }
    },

    async loadHistory (id: string, beforeId?: string, opts: { cap?: number } = {}) {
      const cap = Math.min(2000, Math.max(500, opts.cap ?? 500))
      this.historyLoading = true
      try {
        const res = await api.get(`/messages/${id}`, { params: { beforeId, count: 30 } })
        const page: Message[] = res.data
        const existing = this.messagesByConv[id] ?? []

        const seen = new Set(existing.map(m => m.id))
        const fresh = page.filter(m => !seen.has(m.id))
        // ★ 乐观发送竞争：这一页历史可能已经包含我们刚发出、还在 pending 的消息
        const rest: Message[] = []
        for (const fm of fresh) {
          if (!settlePending(existing, fm)) {
            rest.push(fm)
          }
        }
        let merged
        if (id === SYSTEM_CONV_ID && !beforeId) {
          // 系统通知：服务端会过滤已撤回/已删除的通知，以最新一页为准，避免本地缓存或旧内存列表把已删除的通知重新显示出来
          merged = page
        } else if (beforeId) {

          merged = [...rest, ...existing]
        } else {

          merged = [...existing, ...rest]
        }
        // 内存上限：按调用方的 cap 淘汰最旧（默认 500，翻历史时动态放大）
        if (merged.length > cap) {
          merged = merged.slice(-cap)
        }
        // 缓存回填 + 服务端分页 + 实时消息三路合并后统一按时间升序，保证历史位置稳定
        merged.sort((a, b) => (a.createdAt ?? '').localeCompare(b.createdAt ?? ''))
        this.messagesByConv[id] = merged
        // 只有确实拉到底时才标记没有更多历史，避免覆盖已有状态
        this.historyHasMore[id] = page.length === 30 || (this.historyHasMore[id] ?? false)

        scheduleMessagePersist(id)
      } finally {
        this.historyLoading = false
      }
    },

    async send (conv: Conversation, msg: Partial<Message>) {
      const meId = useAuthStore().user?.id ?? ''
      const localKey = makeLocalKey()
      const optimistic: Message = {
        id: localKey,
        conversationId: conv.id,
        senderId: meId,
        type: msg.type ?? 'text',
        content: msg.content ?? '',
        imageId: msg.imageId,
        voiceSeconds: msg.voiceSeconds,
        fileName: msg.fileName,
        fileSize: msg.fileSize,
        stickerEmoji: msg.stickerEmoji,
        quoteJson: msg.quoteJson,
        pat: msg.type === 'pat' ? true : undefined,
        patTarget: msg.patTarget,
        createdAt: new Date().toISOString(),
        localKey,
        pending: true,
      }

      const list = (this.messagesByConv[conv.id] ??= [])
      list.push(optimistic)
      const s0 = this.sessions.find(x => x.id === conv.id)
      if (s0) {
        s0.lastMessage = optimistic
        s0.lastAt = optimistic.createdAt
      }

      const body = {
        conversationId: conv.id,
        type: msg.type ?? 'text',
        content: msg.content ?? '',
        imageId: msg.imageId,
        voiceSeconds: msg.voiceSeconds,
        fileName: msg.fileName,
        fileSize: msg.fileSize,
        stickerEmoji: msg.stickerEmoji,
        quoteJson: msg.quoteJson,
        forwardJson: (msg as Partial<Message> & { forwardJson?: string }).forwardJson,
        patTarget: msg.patTarget,

        clientMsgId: localKey,
      }

      try {
        const res = await api.post('/messages', body)
        const created = res.data as Message
        // await 期间会话数组可能被 loadHistory/openConversation 整体替换：必须重新解析「活数组」，否则写进的是脱离 store 的旧数组 → 气泡永久转圈
        const live = this.messagesByConv[conv.id] ?? list
        const i = live.findIndex(m => m.localKey === localKey)
        replaceAt(live, i, { ...created, localKey })
        const s = this.sessions.find(x => x.id === conv.id)
        if (s) {
          s.lastMessage = created
          s.lastAt = created.createdAt
        }

        scheduleMessagePersist(conv.id)
        return created
      } catch (error) {
        const live = this.messagesByConv[conv.id] ?? list
        const i = live.findIndex(m => m.localKey === localKey)
        const cur = at(live, i)

        if (cur && cur.pending) {
          replaceAt(live, i, { ...cur, pending: false, failed: true })
        }
        throw error
      }
    },

    async retrySend (convId: string, localKey: string) {
      const list = this.messagesByConv[convId]
      if (!list) {
        return
      }
      const i = list.findIndex(x => x.localKey === localKey)
      const m = at(list, i)
      if (!m || !m.failed) {
        return
      }
      replaceAt(list, i, { ...m, pending: true, failed: false })
      try {
        const res = await api.post('/messages', {
          conversationId: convId,
          type: m.type,
          content: m.content ?? '',
          imageId: m.imageId,
          voiceSeconds: m.voiceSeconds,
          fileName: m.fileName,
          fileSize: m.fileSize,
          stickerEmoji: m.stickerEmoji,
          quoteJson: m.quoteJson,
          patTarget: m.patTarget,
          clientMsgId: localKey,
        })
        const created = res.data as Message
        const live = this.messagesByConv[convId] ?? list
        const j = live.findIndex(x => x.localKey === localKey)
        replaceAt(live, j, { ...created, localKey })
        scheduleMessagePersist(convId)
      } catch {
        const live = this.messagesByConv[convId] ?? list
        const j = live.findIndex(x => x.localKey === localKey)
        const cur = at(live, j)
        if (cur) {
          replaceAt(live, j, { ...cur, pending: false, failed: true })
        }
      }
    },
    async recall (message: Message) {
      const res = await api.post(`/messages/${message.id}/recall`)
      message.recalled = true
      message.content = ''
      this.applyIncoming(res.data)
    },
    setPresence (userId: string, online: boolean) {
      this.presence[userId] = online
    },

    setPresenceSnapshot (snapshot: Record<string, boolean>) {
      const next: Record<string, boolean> = {}
      if (snapshot && typeof snapshot === 'object') {
        for (const [uid, online] of Object.entries(snapshot)) {
          if (uid) next[uid] = !!online
        }
      }
      this.presence = next
    },

    applyNoticeConfirmed (groupId: string, payload: { userId: string, nickname: string, confirmedAt: string, confirmed: number, total: number }) {
      this.noticeConfirmed[groupId] = {
        last: { nickname: payload.nickname, at: payload.confirmedAt },
        confirmed: payload.confirmed,
        total: payload.total,
      }
    },

    applyNoticeUpdated (groupId: string) {
      delete this.noticeConfirmed[groupId]
      this.noticeVersion[groupId] = (this.noticeVersion[groupId] ?? 0) + 1
    },

    applyTyping (conversationId: string, userId: string, meId: string) {
      if (!conversationId || !userId || userId === meId) return
      this.typingBy[conversationId] = { userId, at: Date.now() }
    },

    async refreshConversation (id: string) {
      if (!this.messagesByConv[id]) return
      await this.loadHistory(id)
      await this.loadSessions().catch(() => {})
    },
    markRead (conversationId: string) {
      const s = this.sessions.find(x => x.id === conversationId)
      if (s) {
        s.unread = 0
      }
    },
    async togglePin (id: string, pinned: boolean) {
      await api.put(`/conversations/${id}`, { pinned })
      const s = this.sessions.find(x => x.id === id)
      if (s) {
        s.pinned = pinned
      }
      await this.loadSessions()
    },
    async toggleMute (id: string, muted: boolean) {
      await api.put(`/conversations/${id}`, { muted })
      const s = this.sessions.find(x => x.id === id)
      if (s) s.muted = muted
    },

    async hideFromList (id: string) {
      await api.put(`/conversations/${id}`, { hidden: true })
      const s = this.sessions.find(x => x.id === id)
      if (s) s.hidden = true
    },

    async toggleFold (id: string, folded: boolean) {
      await api.put(`/conversations/${id}`, { folded })
      const s = this.sessions.find(x => x.id === id)
      if (s) s.folded = folded

      await this.loadSessions().catch(() => {})
    },
  },
})
