package main

import "sort"

const momentStrangerWindow = 10

func (a *App) findMomentLocked(id string) *Moment {
	for _, x := range a.Store.Moments {
		if x.Id == id {
			return x
		}
	}
	return nil
}

func (a *App) momentIsFriend(me, authorId string) bool {
	for _, c := range a.Store.Contacts[me] {
		if c.OtherUserId == authorId {
			return true
		}
	}
	return false
}

func (a *App) momentIsVisible(m *Moment, me string) bool {
	if m.AuthorId == me {
		return true
	}
	if m.Scope == "private" {
		return false
	}
	if m.Scope == "friends" {
		return a.momentIsFriend(me, m.AuthorId)
	}

	if a.momentIsFriend(me, m.AuthorId) {
		return true
	}
	author, ok := a.Store.Users[m.AuthorId]
	if !ok {
		return false
	}
	if v, exists := author.Privacy["strangerMoments"]; exists && !v {
		return false
	}

	var all []*Moment
	for _, x := range a.Store.Moments {
		if x.AuthorId == m.AuthorId && x.Scope == "all" {
			all = append(all, x)
		}
	}
	sortMomentsByCreatedAtDesc(all)
	if len(all) > momentStrangerWindow {
		all = all[:momentStrangerWindow]
	}
	for _, x := range all {
		if x.Id == m.Id {
			return true
		}
	}
	return false
}

func (a *App) momentAuthorDto(authorId string) any {
	u, ok := a.Store.Users[authorId]
	if !ok {
		return nil
	}
	return map[string]any{
		"id":       u.Id,
		"nickname": u.Nickname,
		"avatar":   u.Avatar,
	}
}

func (a *App) momentDto(m *Moment) map[string]any {
	likes := make([]any, 0, len(m.Likes))
	for _, l := range m.Likes {
		nickname := "未知用户"
		if u, ok := a.Store.Users[l]; ok {
			nickname = u.Nickname
		}
		likes = append(likes, map[string]any{
			"userId":   l,
			"nickname": nickname,
		})
	}

	comments := make([]any, 0, len(m.Comments))
	for _, c := range m.Comments {
		nickname := "未知用户"
		if u, ok := a.Store.Users[c.UserId]; ok {
			nickname = u.Nickname
		}
		comments = append(comments, map[string]any{
			"id":        c.Id,
			"userId":    c.UserId,
			"nickname":  nickname,
			"text":      c.Text,
			"createdAt": c.CreatedAt,
		})
	}

	return map[string]any{
		"id":        m.Id,
		"text":      m.Text,
		"images":    m.Images,
		"scope":     m.Scope,
		"createdAt": m.CreatedAt,
		"author":    a.momentAuthorDto(m.AuthorId),
		"likes":     likes,
		"comments":  comments,
	}
}

func sortMomentsByCreatedAtDesc(list []*Moment) {
	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.Time.After(list[j].CreatedAt.Time)
	})
}
