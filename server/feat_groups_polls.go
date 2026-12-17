package main

import "net/http"

type createPollReq struct {
	Title   string
	Options []string
	Multi   bool
}

func (a *App) createPoll(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	var req createPollReq
	_ = readJSON(r, &req)

	title, _ := Clean(req.Title, 60)
	rawOptions := []string{}
	for _, o := range req.Options {
		if v, ok := Clean(o, 40); ok {
			rawOptions = append(rawOptions, v)
		}
	}
	optionTexts := []string{}
	seen := map[string]bool{}
	for _, o := range rawOptions {
		if !seen[o] {
			seen[o] = true
			optionTexts = append(optionTexts, o)
		}
	}
	if len(optionTexts) > 20 {
		optionTexts = optionTexts[:20]
	}

	if title == "" {
		fail(w, http.StatusBadRequest, "投票需要标题")
		return
	}
	if len(rawOptions) >= 2 && len(optionTexts) < len(rawOptions) {
		fail(w, http.StatusBadRequest, "选项不能重复，请修改重复的选项")
		return
	}
	if len(optionTexts) < 2 {
		fail(w, http.StatusBadRequest, "投票需要标题和至少 2 个选项")
		return
	}

	var poll *Poll
	a.Store.Lock()
	g, found := a.Store.Groups[id]
	if !found || !groupHasMember(g, me) {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "群不存在或你不是群成员")
		return
	}
	if len(g.Polls) >= 100 {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "本群投票已达上限（100 个），请先让发起人删除旧投票")
		return
	}
	poll = &Poll{
		Id:        newGUID(),
		Title:     title,
		Multi:     req.Multi,
		CreatedBy: me,
		CreatedAt: Now(),
		Options:   make([]PollOption, 0, len(optionTexts)),
	}
	for _, t := range optionTexts {
		poll.Options = append(poll.Options, PollOption{Text: t})
	}
	g.Polls = append(g.Polls, *poll)
	pc := clonePoll(*poll)
	a.Store.MarkDirty()
	a.Store.Unlock()

	ok(w, pc)
}

func (a *App) listPolls(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()
	defer a.Store.Unlock()

	g, found := a.Store.Groups[id]
	if !found || !groupHasMember(g, me) {
		fail(w, http.StatusNotFound, "群不存在或你不是群成员")
		return
	}
	ok(w, g.Polls)
}

type pollVoteReq struct {
	Option int
}

func (a *App) votePoll(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	pollId := r.PathValue("pollId")
	var req pollVoteReq
	_ = readJSON(r, &req)

	var poll *Poll
	a.Store.Lock()
	g, found := a.Store.Groups[id]
	if !found || !groupHasMember(g, me) {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "群不存在或你不是群成员")
		return
	}
	for i := range g.Polls {
		if g.Polls[i].Id == pollId {
			poll = &g.Polls[i]
			break
		}
	}
	if poll == nil {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "投票不存在")
		return
	}
	if poll.Closed {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "投票已截止")
		return
	}
	if req.Option < 0 || req.Option >= len(poll.Options) {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "选项不合法")
		return
	}

	alreadyVoted := false
	for _, uid := range poll.Options[req.Option].UserIds {
		if uid == me {
			alreadyVoted = true
			break
		}
	}
	for i := range poll.Options {
		ids := poll.Options[i].UserIds[:0]
		for _, uid := range poll.Options[i].UserIds {
			if uid != me {
				ids = append(ids, uid)
			}
		}
		poll.Options[i].UserIds = ids
	}
	if !poll.Multi || !alreadyVoted {
		poll.Options[req.Option].UserIds = append(poll.Options[req.Option].UserIds, me)
	}
	pc := clonePoll(*poll)
	a.Store.MarkDirty()
	a.Store.Unlock()

	a.Hub.BroadcastPoll(id, pc)
	ok(w, pc)
}

func (a *App) closePoll(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	pollId := r.PathValue("pollId")

	var poll *Poll
	a.Store.Lock()
	g, found := a.Store.Groups[id]
	if !found || !groupHasMember(g, me) {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "群不存在或你不是群成员")
		return
	}
	for i := range g.Polls {
		if g.Polls[i].Id == pollId {
			poll = &g.Polls[i]
			break
		}
	}
	if poll == nil {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "投票不存在")
		return
	}
	if poll.CreatedBy != me && !isGroupManager(findMember(g, me)) {
		a.Store.Unlock()
		forbidPlain(w)
		return
	}
	poll.Closed = true
	pc := clonePoll(*poll)
	a.Store.MarkDirty()
	a.Store.Unlock()

	a.Hub.BroadcastPoll(id, pc)
	ok(w, pc)
}

func clonePoll(p Poll) Poll {
	out := p
	if len(p.Options) > 0 {
		out.Options = make([]PollOption, len(p.Options))
		for i, o := range p.Options {
			out.Options[i].Text = o.Text
			if len(o.UserIds) > 0 {
				out.Options[i].UserIds = append([]string(nil), o.UserIds...)
			}
		}
	}
	return out
}
