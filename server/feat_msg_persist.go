package main

func (s *DataStore) markMsgUpsertLocked(m *Message) {
	if m == nil || m.Id == "" {
		return
	}
	if s.msgUpsert == nil {
		s.msgUpsert = map[string]*Message{}
	}
	if s.msgRemove == nil {
		s.msgRemove = map[string]bool{}
	}
	delete(s.msgRemove, m.Id)
	s.msgUpsert[m.Id] = m
	s.MarkDirtyOf("messages", "conversations")
}

func (s *DataStore) markMsgRemoveLocked(id string) {
	if id == "" {
		return
	}
	if s.msgRemove == nil {
		s.msgRemove = map[string]bool{}
	}
	if s.msgUpsert == nil {
		s.msgUpsert = map[string]*Message{}
	}
	delete(s.msgUpsert, id)
	s.msgRemove[id] = true
	s.MarkDirtyOf("messages", "conversations")
}

func (s *DataStore) requeueMsgPending(p *msgPending) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requeueMsgPendingLocked(p)
}

func (s *DataStore) requeueMsgPendingLocked(p *msgPending) {
	if p == nil {
		return
	}
	if s.msgUpsert == nil {
		s.msgUpsert = map[string]*Message{}
	}
	if s.msgRemove == nil {
		s.msgRemove = map[string]bool{}
	}
	for id, m := range p.upsert {
		if _, gone := p.remove[id]; gone {
			continue
		}
		if _, exists := s.msgUpsert[id]; !exists {
			s.msgUpsert[id] = m
		}
	}
	for id := range p.remove {
		if _, exists := s.msgUpsert[id]; !exists {
			s.msgRemove[id] = true
		}
	}
	s.MarkDirtyOf("messages", "conversations")
}
