package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type BgItem struct {
	Name       string
	SizeBytes  int64
	ModifiedAt Time
}

var sliderBgNameRe = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,64}\.png$`)

const sliderBgMaxBytes = 512 * 1024

type SliderBackgroundStore struct {
	mu       sync.Mutex
	app      *App
	rgbaList [][]byte
	cacheAt  time.Time
}

func NewSliderBackgroundStore(a *App) *SliderBackgroundStore {
	return &SliderBackgroundStore{app: a}
}

func (s *SliderBackgroundStore) dir() string {
	return filepath.Join(dataDir(), "slider-bg")
}

func (s *SliderBackgroundStore) EnsureSeeded() {
	defer func() { _ = recover() }()
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.dir()
	_ = os.MkdirAll(dir, 0o700)
	if files, _ := filepath.Glob(filepath.Join(dir, "*.png")); len(files) > 0 {
		return
	}
	for i := 1; i <= 20; i++ {
		png := generateBuiltInBg(i)
		_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("bg-%02d.png", i)), png, 0o600)
	}
	s.app.Log.Write("auth", map[string]any{"ts": Now(), "result": "slider-bg-seeded", "count": 20})
}

func (s *SliderBackgroundStore) List(page, pageSize int) (total, pages int, items []BgItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.enumerateSortedLocked()
	total = len(all)
	if pageSize < 1 {
		pageSize = 1
	}
	pages = int(math.Max(1, math.Ceil(float64(total)/float64(pageSize))))
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	start := (page - 1) * pageSize
	end := start + pageSize
	if start > total {
		start = total
	}
	if end > total {
		end = total
	}
	items = make([]BgItem, 0, end-start)
	for _, f := range all[start:end] {
		if st, err := os.Stat(f); err == nil {
			items = append(items, BgItem{
				Name:       filepath.Base(f),
				SizeBytes:  st.Size(),
				ModifiedAt: Time{st.ModTime().UTC()},
			})
		}
	}
	return total, pages, items
}

func (s *SliderBackgroundStore) Read(name string) []byte {
	if !sliderBgNameRe.MatchString(name) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	absDir, _ := filepath.Abs(s.dir())
	absFull, _ := filepath.Abs(filepath.Join(s.dir(), name))
	if !strings.HasPrefix(absFull, absDir) || !fileExists(absFull) {
		return nil
	}
	b, err := os.ReadFile(absFull)
	if err != nil {
		return nil
	}
	return b
}

func (s *SliderBackgroundStore) Add(fileName string, data []byte) string {
	if strings.TrimSpace(fileName) == "" {
		return "文件名不能为空"
	}
	name := strings.TrimSpace(filepath.Base(fileName))
	if !sliderBgNameRe.MatchString(name) {
		return "文件名只能包含字母/数字/下划线/中划线，且以 .png 结尾（≤64 字符）"
	}
	if len(data) == 0 {
		return "文件为空"
	}
	if len(data) > sliderBgMaxBytes {
		return "背景图不能超过 512KB"
	}
	if len(data) < 57 || !bytes.Equal(data[:8], filePngSig) {
		return "只接受 PNG 图片"
	}
	w, h, _, ok := decodePng(data)
	if !ok {
		return "PNG 无法解析（需要 8-bit RGB/RGBA、无隔行）"
	}
	if w != 300 || h != 150 {
		return fmt.Sprintf("背景图必须为 300x150 像素（当前 %dx%d）", w, h)
	}

	s.mu.Lock()
	dir := s.dir()
	_ = os.MkdirAll(dir, 0o700)
	err := writeFileAtomic(filepath.Join(dir, name), data)
	s.rgbaList = nil
	s.cacheAt = time.Time{}
	s.mu.Unlock()
	if err != nil {
		return "写入失败，请稍后重试"
	}
	s.app.Log.Write("auth", map[string]any{"ts": Now(), "result": "slider-bg-added", "name": name})
	return ""
}

func (s *SliderBackgroundStore) Delete(name string) bool {
	if !sliderBgNameRe.MatchString(name) {
		return false
	}
	s.mu.Lock()
	absDir, _ := filepath.Abs(s.dir())
	absFull, _ := filepath.Abs(filepath.Join(s.dir(), name))
	ok := strings.HasPrefix(absFull, absDir) && fileExists(absFull)
	if ok {
		_ = os.Remove(absFull)
		s.rgbaList = nil
		s.cacheAt = time.Time{}
	}
	s.mu.Unlock()
	if !ok {
		return false
	}
	s.app.Log.Write("auth", map[string]any{"ts": Now(), "result": "slider-bg-deleted", "name": name})
	return true
}

func (s *SliderBackgroundStore) PickRandom() []byte {
	defer func() { _ = recover() }()
	s.mu.Lock()
	defer s.mu.Unlock()
	files, _ := filepath.Glob(filepath.Join(s.dir(), "*.png"))
	if len(files) == 0 {
		return nil
	}
	path := files[randomInt(len(files))]
	b, err := os.ReadFile(path)
	if err != nil || len(b) > sliderBgMaxBytes {
		return nil
	}
	return b
}

func (s *SliderBackgroundStore) PickRandomRGBA() []byte {
	defer func() { _ = recover() }()
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	// 底图只会在 Add/Delete 时变化（那两处已主动清空缓存），这里不再每 30 秒重复解码全部 PNG。
	if s.rgbaList == nil || now.Sub(s.cacheAt) > 30*time.Minute {
		s.rgbaList = make([][]byte, 0, 20)
		files, _ := filepath.Glob(filepath.Join(s.dir(), "*.png"))
		for _, path := range files {
			info, err := os.Stat(path)
			if err != nil || info.Size() > sliderBgMaxBytes {
				continue
			}
			b, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			if w, h, rgba, ok := decodePng(b); ok && w == 300 && h == 150 {
				s.rgbaList = append(s.rgbaList, rgba)
			}
		}
		s.cacheAt = now
	}
	if len(s.rgbaList) == 0 {
		return nil
	}
	src := s.rgbaList[randomInt(len(s.rgbaList))]
	out := make([]byte, len(src))
	copy(out, src)
	return out
}

func (s *SliderBackgroundStore) enumerateSortedLocked() []string {
	dir := s.dir()
	_ = os.MkdirAll(dir, 0o700)
	files, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(filepath.Base(files[i])) < strings.ToLower(filepath.Base(files[j]))
	})
	return files
}

var bgSchemes = [][9]byte{
	{168, 213, 186, 120, 176, 150, 74, 144, 110},
	{255, 205, 150, 236, 150, 100, 200, 110, 70},
	{90, 110, 180, 55, 65, 140, 60, 70, 150},
	{120, 180, 200, 80, 140, 165, 40, 120, 150},
}

func scaleBgColor(c [3]byte, k float64) [3]byte {
	return [3]byte{
		byte(clampFloat64(float64(c[0])*k, 0, 255)),
		byte(clampFloat64(float64(c[1])*k, 0, 255)),
		byte(clampFloat64(float64(c[2])*k, 0, 255)),
	}
}

func clampFloat64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func generateBuiltInBg(style int) []byte {
	canvas := newRaster(300, 150)
	family := (style - 1) % 5
	scheme := (style - 1) / 5
	sch := bgSchemes[scheme]
	top := [3]byte{sch[0], sch[1], sch[2]}
	bottom := [3]byte{sch[3], sch[4], sch[5]}
	main := [3]byte{sch[6], sch[7], sch[8]}
	canvas.verticalGradient(top, bottom)

	switch family {
	case 0:
		for layer := 0; layer < 3; layer++ {
			phase := float64(layer)*2.1 + float64(scheme)
			amp := 14 + layer*9
			baseY := 78 + layer*24
			shade := scaleBgColor(main, 0.75+float64(layer)*0.12)
			for x := 0; x < 300; x++ {
				y := float64(baseY) +
					math.Sin(float64(x)*0.021+phase)*float64(amp) +
					math.Sin(float64(x)*0.052+phase*2.3)*float64(amp)*0.45
				canvas.fillRect(float64(x), y, 1, 150-y, shade[0], shade[1], shade[2], 0.85)
			}
		}
	case 1:
		for band := 0; band < 4; band++ {
			phase := float64(band)*1.4 + float64(scheme)*0.7
			midY := 36 + band*26
			shade := scaleBgColor(main, 0.7+float64(band)*0.15)
			for x := 0; x < 300; x++ {
				c := float64(midY) + math.Sin(float64(x)*0.03+phase)*10 + math.Sin(float64(x)*0.011-phase)*6
				canvas.fillRect(float64(x), c-5, 1, 10, shade[0], shade[1], shade[2], 0.5)
			}
		}
	case 2:
		canvas.verticalGradient([3]byte{30, 34, 68}, [3]byte{10, 12, 30})
		for i := 0; i < 90; i++ {
			canvas.fillCircle(
				float64(randomInt(300)), float64(randomInt(150)),
				float64(randomIntRange(1, 3))*0.6, 255, 255, 255,
				0.35+float64(randomInt(60))/100.0)
		}
		canvas.fillCircle(236, 38, 20, 255, 244, 214, 0.95)
		canvas.fillCircle(226, 32, 18, 30, 34, 68, 1.0)
	case 3:
		for band := 0; band < 3; band++ {
			shade := scaleBgColor(main, 0.8+float64(band)*0.3)
			phase := float64(band)*2.0 + float64(scheme)
			for x := 0; x < 300; x++ {
				c := float64(40+band*30) + math.Sin(float64(x)*0.017+phase)*22
				canvas.softBlob(float64(x), c, 26, shade[0], shade[1], shade[2], 0.05)
			}
		}
		for i := 0; i < 26; i++ {
			canvas.fillCircle(float64(randomInt(300)), float64(randomInt(150)), 0.7, 255, 255, 255, 0.4)
		}
	default:
		cx := 80 + scheme*40
		for r := 14; r <= 70; r += 14 {
			canvas.fillCircle(float64(cx), 75, float64(r), main[0], main[1], main[2], 0.10)
		}
		for gy := 16; gy < 150; gy += 22 {
			for gx := 190; gx < 300; gx += 22 {
				canvas.fillCircle(float64(gx), float64(gy), 2.4, main[0], main[1], main[2], 0.35)
			}
		}
		canvas.fillRoundRect(40, 40, 60, 60, 10, main[0], main[1], main[2], 0.22)
	}

	canvas.noise(160, 255, 255, 255, 0.045)
	return canvas.toPng()
}

type LoginBgConfig struct {
	Mode        string `json:"mode"`
	RippleColor string `json:"rippleColor"`
	Color       string `json:"color"`
	Image       string `json:"image"`
}

var loginBgNameRe = regexp.MustCompile(`^[A-Za-z0-9_\-]{1,64}\.(png|jpg|jpeg|webp)$`)
var hexColorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

const loginBgMaxBytes = 1 * 1024 * 1024

type LoginBackgroundStore struct {
	mu  sync.Mutex
	app *App
}

func NewLoginBackgroundStore(a *App) *LoginBackgroundStore {
	return &LoginBackgroundStore{app: a}
}

func (l *LoginBackgroundStore) dir() string {
	return filepath.Join(dataDir(), "login-bg")
}

func (l *LoginBackgroundStore) configPath() string {
	return filepath.Join(dataDir(), "login-bg.json")
}

func defaultLoginBg() LoginBgConfig {
	return LoginBgConfig{Mode: "ripple", RippleColor: "#2f6fed", Color: "#2f6fed", Image: ""}
}

func (l *LoginBackgroundStore) Get() LoginBgConfig {
	l.mu.Lock()
	defer l.mu.Unlock()
	raw, err := os.ReadFile(l.configPath())
	if err == nil {
		var c LoginBgConfig
		if json.Unmarshal(raw, &c) == nil {
			if c.Mode == "image" && !fileExists(filepath.Join(l.dir(), c.Image)) {
				c.Mode = "ripple"
			}
			return c
		}
	}
	return defaultLoginBg()
}

func (l *LoginBackgroundStore) Save(c LoginBgConfig) {
	switch c.Mode {
	case "ripple", "color", "image":
	default:
		c.Mode = "ripple"
	}
	c.RippleColor = sanitizeHex(c.RippleColor, "#2f6fed")
	c.Color = sanitizeHex(c.Color, "#2f6fed")
	if c.Mode != "image" || !fileExists(filepath.Join(l.dir(), c.Image)) {
		c.Image = ""
	}
	if c.Mode == "image" && strings.TrimSpace(c.Image) == "" {
		c.Mode = "ripple"
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	raw, err := json.MarshalIndent(c, "", "  ")
	if err == nil {
		if werr := writeFileAtomic(l.configPath(), raw); werr == nil {
			restrictToOwner(l.configPath())
		}
	}
	l.app.Log.Write("auth", map[string]any{"ts": Now(), "result": "login-bg-updated", "mode": c.Mode})
}

func (l *LoginBackgroundStore) List() (total int, items []BgItem) {
	l.mu.Lock()
	defer l.mu.Unlock()
	dir := l.dir()
	_ = os.MkdirAll(dir, 0o700)
	entries, _ := os.ReadDir(dir)
	var files []string
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(filepath.Base(files[i])) < strings.ToLower(filepath.Base(files[j]))
	})
	items = make([]BgItem, 0, len(files))
	for _, f := range files {
		if st, err := os.Stat(f); err == nil {
			items = append(items, BgItem{
				Name:       filepath.Base(f),
				SizeBytes:  st.Size(),
				ModifiedAt: Time{st.ModTime().UTC()},
			})
		}
	}
	return len(items), items
}

func (l *LoginBackgroundStore) Read(name string) []byte {
	if !loginBgNameRe.MatchString(name) {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	absDir, _ := filepath.Abs(l.dir())
	absFull, _ := filepath.Abs(filepath.Join(l.dir(), name))
	if !strings.HasPrefix(absFull, absDir) || !fileExists(absFull) {
		return nil
	}
	b, err := os.ReadFile(absFull)
	if err != nil {
		return nil
	}
	return b
}

func (l *LoginBackgroundStore) Add(fileName string, data []byte) string {
	if strings.TrimSpace(fileName) == "" {
		return "文件名不能为空"
	}
	name := strings.TrimSpace(filepath.Base(fileName))
	if !loginBgNameRe.MatchString(name) {
		return "文件名只能含字母/数字/下划线/中划线，且以 .png/.jpg/.jpeg/.webp 结尾（≤64 字符）"
	}
	if len(data) == 0 {
		return "文件为空"
	}
	if len(data) > loginBgMaxBytes {
		return "登录背景图不能超过 1MB"
	}
	if !imageMagicMatch(data, filepath.Ext(name)) {
		return "只接受真实的 PNG / JPEG / WebP 图片"
	}

	l.mu.Lock()
	dir := l.dir()
	_ = os.MkdirAll(dir, 0o700)
	err := writeFileAtomic(filepath.Join(dir, name), data)
	l.mu.Unlock()
	if err != nil {
		return "写入失败，请稍后重试"
	}
	l.app.Log.Write("auth", map[string]any{"ts": Now(), "result": "login-bg-added", "name": name})
	return ""
}

func (l *LoginBackgroundStore) Delete(name string) bool {
	if !loginBgNameRe.MatchString(name) {
		return false
	}
	l.mu.Lock()
	absDir, _ := filepath.Abs(l.dir())
	absFull, _ := filepath.Abs(filepath.Join(l.dir(), name))
	ok := strings.HasPrefix(absFull, absDir) && fileExists(absFull)
	if ok {
		_ = os.Remove(absFull)
	}
	l.mu.Unlock()
	if !ok {
		return false
	}
	l.app.Log.Write("auth", map[string]any{"ts": Now(), "result": "login-bg-deleted", "name": name})
	return true
}

func sanitizeHex(v, fallback string) string {
	v = strings.TrimSpace(v)
	if v == "" || len(v) < 7 || !hexColorRe.MatchString(v) {
		return fallback
	}
	return "#" + strings.ToUpper(v[1:7])
}
