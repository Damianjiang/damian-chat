package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type swEntry struct {
	Word  string
	Lower string
}

type SensitiveWordService struct {
	app   *App
	mu    sync.Mutex
	words []swEntry
}

func NewSensitiveWordService(a *App) *SensitiveWordService {
	return &SensitiveWordService{app: a}
}

func (s *SensitiveWordService) sensitiveFilePath() string {
	return filepath.Join(dataDir(), "sensitive.json")
}

var defaultSensitiveWords = []string{"赌博", "诈骗", "色情", "违禁品", "代开发票", "办证"}

func (s *SensitiveWordService) EnsureSeeded() {
	s.Reload()
}

func (s *SensitiveWordService) Reload() {
	var source []string
	if fileExists(s.sensitiveFilePath()) {
		b, err := os.ReadFile(s.sensitiveFilePath())
		if err != nil {
			fmt.Fprintf(os.Stderr, "[敏感词] 警告：无法读取 %s，本次使用内置默认词库。请修复该文件权限后重启。\n", s.sensitiveFilePath())
			source = defaultSensitiveWords
		} else {
			var doc struct {
				Words []string `json:"words"`
			}
			if json.Unmarshal(b, &doc) != nil {
				source = defaultSensitiveWords
			} else {
				source = doc.Words
			}
		}
	} else {
		source = defaultSensitiveWords
	}

	entries := make([]swEntry, 0, len(source))
	seen := map[string]bool{}
	for _, w := range source {
		t := strings.TrimSpace(w)
		if t == "" {
			continue
		}
		l := strings.ToLower(t)
		if seen[l] {
			continue
		}
		seen[l] = true
		entries = append(entries, swEntry{Word: t, Lower: l})
	}
	if len(entries) == 0 {
		for _, w := range defaultSensitiveWords {
			entries = append(entries, swEntry{Word: w, Lower: strings.ToLower(w)})
		}
	}
	// 长词优先，避免「色」「情」先被单独命中而漏掉「色情」整体；同时预小写。
	sort.Slice(entries, func(i, j int) bool { return len(entries[i].Word) > len(entries[j].Word) })

	s.mu.Lock()
	s.words = entries
	s.mu.Unlock()

	if !fileExists(s.sensitiveFilePath()) {
		s.saveLockedWords()
	}
}

func (s *SensitiveWordService) saveLockedWords() {
	defer func() { _ = recover() }()
	s.mu.Lock()
	words := make([]string, 0, len(s.words))
	for _, e := range s.words {
		words = append(words, e.Word)
	}
	s.mu.Unlock()
	b, err := json.MarshalIndent(map[string]any{"words": words}, "", "  ")
	if err != nil {
		return
	}
	if err := writeFileAtomic(s.sensitiveFilePath(), b); err != nil {
		fmt.Fprintf(os.Stderr, "[敏感词] 写入 %s 失败：%v（仅内存生效）\n", s.sensitiveFilePath(), err)
		return
	}
	restrictToOwner(s.sensitiveFilePath())
}

func (s *SensitiveWordService) Contains(text string) bool {
	if text == "" {
		return false
	}
	s.mu.Lock()
	words := s.words
	s.mu.Unlock()
	if len(words) == 0 {
		return false
	}
	lower := []rune(strings.ToLower(text))
	for _, w := range words {
		if w.Word == "" {
			continue
		}
		if runeContains(lower, []rune(w.Lower)) {
			return true
		}
	}
	return false
}

func (s *SensitiveWordService) Filter(text string) string {
	if text == "" {
		return text
	}
	s.mu.Lock()
	words := s.words
	s.mu.Unlock()
	if len(words) == 0 {
		return text
	}
	lowerInput := []rune(strings.ToLower(text))
	result := []rune(text)
	for _, w := range words {
		if w.Word == "" {
			continue
		}
		result = maskSensitiveWord(result, []rune(w.Word), []rune(w.Lower), lowerInput)
	}
	return string(result)
}

func runeContains(src, sub []rune) bool {
	if len(sub) == 0 {
		return true
	}
	if len(src) < len(sub) {
		return false
	}
	for i := 0; i+len(sub) <= len(src); i++ {
		match := true
		for j := range sub {
			if src[i+j] != sub[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func maskSensitiveWord(result, word, lowerWord, lowerInput []rune) []rune {
	out := make([]rune, 0, len(result))
	i := 0
	for i < len(result) {
		if result[i] == '*' {
			out = append(out, result[i])
			i++
			continue
		}
		if i+len(lowerWord) <= len(lowerInput) && runeContains(lowerInput[i:i+len(lowerWord)], lowerWord) {
			for k := 0; k < len(word); k++ {
				out = append(out, '*')
			}
			i += len(word)
			continue
		}
		out = append(out, result[i])
		i++
	}
	return out
}
