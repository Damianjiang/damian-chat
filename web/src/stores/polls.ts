import { defineStore } from 'pinia'
import { api } from '@/lib/api'
import type { Poll } from '@/types'

export const usePollsStore = defineStore('polls', {
  state: () => ({
    pollsByConv: {} as Record<string, Poll[]>,
  }),
  getters: {
    pollOf: s => (conversationId: string, pollId: string) =>
      s.pollsByConv[conversationId]?.find(p => p.id === pollId) ?? null,
  },
  actions: {

    async load (conversationId: string) {
      try {
        const res = await api.get(`/groups/${conversationId}/polls`)
        this.pollsByConv[conversationId] = res.data as Poll[]
      } catch {  }
    },

    applyUpdated (conversationId: string, poll: Poll) {
      const list = this.pollsByConv[conversationId]
      if (!list) return
      const idx = list.findIndex(p => p.id === poll.id)
      if (idx >= 0) list[idx] = poll
      else list.push(poll)
    },

    async vote (conversationId: string, pollId: string, option: number) {
      const res = await api.post(`/groups/${conversationId}/polls/${pollId}/vote`, { option })
      const poll = res.data as Poll
      this.applyUpdated(conversationId, poll)
      return poll
    },

    async close (conversationId: string, pollId: string) {
      const res = await api.post(`/groups/${conversationId}/polls/${pollId}/close`)
      const poll = res.data as Poll
      this.applyUpdated(conversationId, poll)
      return poll
    },
  },
})
