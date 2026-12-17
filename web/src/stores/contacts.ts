import type { Contact, FriendRequest, Group, User } from '@/types'

import { defineStore } from 'pinia'
import { api } from '@/lib/api'
import { useConversationsStore } from './conversations'

export const useContactsStore = defineStore('contacts', {
  state: () => ({
    items: [] as Contact[],
    indexData: {} as Record<string, { nickname: string, id: string, firstLetter: string, remark: string | null, avatar: string }[]>,
    requests: [] as FriendRequest[],

    acceptingId: '',

    latestRequest: null as { id: string, from: { id: string, nickname: string }, message: string } | null,
    groups: [] as Group[],
    keyword: '',
  }),
  getters: {
    sorted: state => state.items.slice().sort((a, b) => a.firstLetter.localeCompare(b.firstLetter) || a.user.nickname.localeCompare(b.user.nickname, 'zh')),
  },
  actions: {
    async load (keyword?: string) {
      this.keyword = keyword ?? ''
      const res = await api.get('/contacts', { params: { keyword: keyword || undefined, _t: Date.now() } })
      this.items = Array.isArray(res.data) ? [...res.data] : []
      if (!keyword) {
        const conv = useConversationsStore()
        const snap: Record<string, boolean> = { ...conv.presence }
        for (const c of this.items) {
          const uid = c.user?.id
          if (uid) snap[uid] = !!c.user?.online && !c.blocked
        }
        conv.setPresenceSnapshot(snap)
      }
    },
    async loadIndex () {
      const res = await api.get('/contacts/index', { params: { _t: Date.now() } })
      this.indexData = res.data && typeof res.data === 'object' ? { ...res.data } : {}
    },
    async loadRequests () {
      const res = await api.get('/contacts/requests', { params: { _t: Date.now() } })
      this.requests = Array.isArray(res.data) ? [...res.data] : []
    },

    applyIncomingRequest (payload: { id: string, from: { id: string, nickname: string }, message: string }) {
      this.latestRequest = payload
    },
    async acceptRequest (id: string) {
      // 防双击：第二次 POST 会 404 并弹误导性错误（第一次其实已成功）
      if (this.acceptingId === id) return
      this.acceptingId = id
      try {
        await api.post(`/contacts/requests/${id}/accept`)
      } finally {
        this.acceptingId = ''
      }
      this.requests = this.requests.filter(r => r.id !== id)
      await this.load()
      await this.loadIndex()

      const conv = useConversationsStore()
      await conv.loadSessions()
    },
    async rejectRequest (id: string) {
      await api.post(`/contacts/requests/${id}/reject`)
      this.requests = this.requests.filter(r => r.id !== id)
    },

    async addFriend (account: string, message: string) {
      await api.post('/contacts', { phone: account, wxId: account, message })
    },
    async setRemark (id: string, remark: string) {
      await api.put(`/contacts/${id}/remark`, { remark })
      const c = this.items.find(x => x.id === id)
      if (c) {
        c.remark = remark
      }
    },
    async toggleBlock (id: string, blocked: boolean) {
      await api.put(`/contacts/${id}/block`, { blocked })
      const c = this.items.find(x => x.id === id)
      if (c) {
        c.blocked = blocked
      }
    },

    async loadBlocked () {
      const res = await api.get('/contacts/blocked')
      return res.data as Array<{ id: string, blocked: boolean, isFriend: boolean, user: User }>
    },

    async unblock (userId: string) {
      await api.put('/contacts/block', { userId, blocked: false })
      const c = this.items.find(x => x.user?.id === userId)
      if (c) c.blocked = false
      await this.load()
      await this.loadIndex()
    },

    async removeFriend (contactId: string) {
      await api.delete(`/contacts/${contactId}`)
      this.items = this.items.filter(x => x.id !== contactId)
      await this.load()
      await this.loadIndex()
      // 好友关系解除，单聊会话仍保留；刷新会话列表（会话可能已不可发起）
      const conv = useConversationsStore()
      await conv.loadSessions().catch(() => {})
    },
    async loadGroups () {
      const res = await api.get('/groups', { params: { _t: Date.now() } })
      this.groups = Array.isArray(res.data) ? [...res.data] : []
    },
    async createGroup (name: string, memberIds: string[], notice?: string) {
      const res = await api.post('/groups', { name, memberIds, notice })
      this.groups.push(res.data)
      return res.data as Group
    },
  },
})
