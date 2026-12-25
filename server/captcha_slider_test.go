package main

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

// challengeOf 仅供测试读取服务端保存的缺口坐标。
func (s *SliderService) challengeOf(key string) (*sliderChallenge, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, okc := s.challenges[key]
	return c, okc
}

func newTestSliderApp(t *testing.T) (*App, *SliderService) {
	t.Helper()
	app := &App{
		Sec:       &SecuritySettings{},
		Log:       NewLogService(t.TempDir()),
		Guard:     NewLoginGuard(),
		SliderBgs: NewSliderBackgroundStore(nil),
		Slider:    nil,
		ActionRL:  NewActionRateLimiter(),
	}
	app.SliderBgs.app = app
	svc := NewSliderService(app)
	app.Slider = svc
	t.Cleanup(func() {
		app.Log.Close()
	})
	return app, svc
}

// 拼块必须与缺口同尺寸（40×40）、按圆角裁剪、且下发竖直位置 pieceY 供前端对齐。
func TestSliderChallengePieceMatchesGap(t *testing.T) {
	_, svc := newTestSliderApp(t)
	key, image, piece, pieceY := svc.Issue("203.0.113.30")
	if key == "" || image == "" || piece == "" {
		t.Fatal("issue returned empty challenge")
	}
	c, okc := svc.challengeOf(key)
	if !okc {
		t.Fatal("challenge not found")
	}
	if pieceY != c.SlotY {
		t.Fatalf("pieceY=%d must equal slotY=%d", pieceY, c.SlotY)
	}
	if c.SlotX < slotMinX || c.SlotX > slotMaxX || c.SlotY < slotMinY || c.SlotY > slotMaxY {
		t.Fatalf("slot out of range: %d,%d", c.SlotX, c.SlotY)
	}
	if c.SlotX < slotSize {
		t.Fatalf("slot overlaps the piece start area: slotX=%d", c.SlotX)
	}

	raw := strings.TrimPrefix(piece, "data:image/png;base64,")
	png, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("piece base64: %v", err)
	}
	w, h, rgba, ok := decodePng(png)
	if !ok || w != slotSize || h != slotSize {
		t.Fatalf("piece must be %dx%d, got %dx%d ok=%v", slotSize, slotSize, w, h, ok)
	}
	// 圆角外（左上角像素）应保持透明，圆角内（中心）应不透明。
	if a := rgba[3]; a != 0 {
		t.Fatalf("piece corner should be transparent, alpha=%d", a)
	}
	center := ((slotSize/2)*w + slotSize/2) * 4
	if a := rgba[center+3]; a != 255 {
		t.Fatalf("piece center should be opaque, alpha=%d", a)
	}

	imgRaw := strings.TrimPrefix(image, "data:image/png;base64,")
	imgPng, err := base64.StdEncoding.DecodeString(imgRaw)
	if err != nil {
		t.Fatalf("image base64: %v", err)
	}
	iw, ih, _, ok := decodePng(imgPng)
	if !ok || iw != 300 || ih != 150 {
		t.Fatalf("background must be 300x150, got %dx%d ok=%v", iw, ih, ok)
	}
}

// 连续刷新/失败重试不会因为「未完成挑战过多」被 429 卡住：超出上限时淘汰最早的题目。
func TestSliderIssueEvictsOldestInsteadOfDenying(t *testing.T) {
	_, svc := newTestSliderApp(t)
	const ip = "203.0.113.31"
	keys := make([]string, 0, maxOpenChallenges+10)
	for i := 0; i < maxOpenChallenges+10; i++ {
		k, _, _, _ := svc.Issue(ip)
		if k == "" {
			t.Fatalf("issue #%d denied", i+1)
		}
		keys = append(keys, k)
	}
	if _, okc := svc.challengeOf(keys[0]); okc {
		t.Fatal("oldest challenge should have been evicted")
	}
	if _, okc := svc.challengeOf(keys[len(keys)-1]); !okc {
		t.Fatal("latest challenge must stay valid")
	}
	if n := len(svc.challenges); n != maxOpenChallenges {
		t.Fatalf("open challenges = %d, want %d", n, maxOpenChallenges)
	}
}

func humanSamples(dropX int, totalMs int64, events int, jitter bool) []SliderSample {
	out := make([]SliderSample, 0, events+1)
	out = append(out, SliderSample{X: 0, T: 0})
	for i := 1; i <= events; i++ {
		frac := float64(i) / float64(events)
		// 先快后慢的常见人手曲线
		eased := 1 - (1-frac)*(1-frac)
		x := int(eased*float64(dropX) + 0.5)
		if jitter && i%7 == 3 && x > 3 && x < dropX-3 {
			x--
		}
		if i == events {
			x = dropX
		}
		out = append(out, SliderSample{X: x, T: int64(frac * float64(totalMs))})
	}
	return out
}

func TestSliderTrajectoryAcceptsRealisticHumanDrags(t *testing.T) {
	svc := &SliderService{}
	now := time.Now().UTC()
	issued := now.Add(-2 * time.Second)

	cases := []struct {
		name    string
		dropX   int
		samples []SliderSample
	}{
		{"smooth-60hz", 180, humanSamples(180, 900, 54, false)},
		{"smooth-125hz-no-pause", 120, humanSamples(120, 600, 75, false)},
		{"fast-flick", 250, humanSamples(250, 260, 14, false)},
		{"with-jitter-backtrack", 200, humanSamples(200, 1400, 80, true)},
		{"short-drag", 60, humanSamples(60, 300, 10, false)},
		{"coarse-sampling", 150, humanSamples(150, 800, 5, false)},
	}
	for _, tc := range cases {
		c := &sliderChallenge{IssuedAt: issued, SlotX: tc.dropX, SlotY: 40}
		if reason := svc.trajectoryRejectReason(c, tc.samples, tc.dropX, now); reason != "" {
			t.Errorf("%s: human drag rejected: %s", tc.name, reason)
		}
	}
}

func TestSliderTrajectoryRejectsScriptedDrags(t *testing.T) {
	svc := &SliderService{}
	now := time.Now().UTC()

	// 拿到题目后瞬间完成
	c := &sliderChallenge{IssuedAt: now.Add(-50 * time.Millisecond), SlotX: 150}
	if reason := svc.trajectoryRejectReason(c, humanSamples(150, 400, 20, false), 150, now); reason != "too-fast-after-issue" {
		t.Fatalf("instant submit should be rejected, got %q", reason)
	}
	// 瞬移
	c = &sliderChallenge{IssuedAt: now.Add(-2 * time.Second), SlotX: 200}
	teleport := []SliderSample{{X: 0, T: 0}, {X: 200, T: 300}, {X: 200, T: 600}}
	if reason := svc.trajectoryRejectReason(c, teleport, 200, now); reason != "teleport" {
		t.Fatalf("teleport should be rejected, got %q", reason)
	}
	// 超速
	fast := []SliderSample{{X: 0, T: 0}, {X: 60, T: 100}, {X: 140, T: 110}, {X: 200, T: 200}}
	if reason := svc.trajectoryRejectReason(c, fast, 200, now); reason != "speed" {
		t.Fatalf("superhuman speed should be rejected, got %q", reason)
	}
	// 大范围回退
	back := []SliderSample{{X: 0, T: 0}, {X: 40, T: 100}, {X: 70, T: 200}, {X: 5, T: 300}, {X: 60, T: 400}, {X: 110, T: 500}, {X: 160, T: 550}, {X: 200, T: 600}}
	if reason := svc.trajectoryRejectReason(c, back, 200, now); reason != "backtrack" {
		t.Fatalf("large backtrack should be rejected, got %q", reason)
	}
	// 终点与上报落点不一致
	if reason := svc.trajectoryRejectReason(c, humanSamples(180, 600, 20, false), 200, now); reason != "end-mismatch" {
		t.Fatalf("end mismatch should be rejected, got %q", reason)
	}
	// 样本过少
	if reason := svc.trajectoryRejectReason(c, []SliderSample{{X: 0, T: 0}}, 200, now); reason != "samples" {
		t.Fatalf("too few samples should be rejected, got %q", reason)
	}
	// 时间倒流
	regress := []SliderSample{{X: 0, T: 0}, {X: 50, T: 200}, {X: 100, T: 150}, {X: 200, T: 500}}
	if reason := svc.trajectoryRejectReason(c, regress, 200, now); reason != "time-regress" {
		t.Fatalf("time regression should be rejected, got %q", reason)
	}
}

func TestSliderCompleteTolerance(t *testing.T) {
	app, svc := newTestSliderApp(t)
	const ip = "203.0.113.32"
	for _, tc := range []struct {
		offset int
		wantOK bool
	}{
		{0, true},
		{slotTolerance - 1, true},
		{-(slotTolerance - 1), true},
		{slotTolerance + 6, false},
	} {
		key, _, _, _ := svc.Issue(ip)
		c, _ := svc.challengeOf(key)
		time.Sleep(220 * time.Millisecond)
		drop := c.SlotX + tc.offset
		token, reason := svc.Complete(key, ip, drop, humanSamples(drop, 500, 16, false))
		if tc.wantOK && token == "" {
			t.Fatalf("offset %d should pass, rejected: %s", tc.offset, reason)
		}
		if !tc.wantOK && token != "" {
			t.Fatalf("offset %d should fail, passed", tc.offset)
		}
	}
	_ = app
}
