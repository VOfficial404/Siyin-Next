package tts

import (
	"fmt"
	"strings"
	"unicode"
)

// SupportedLanguages lists all GPT-SoVITS / gsv.cpp v0.1.2 text languages.
var SupportedLanguages = []string{
	"zh", "en", "auto", "auto_yue", "ja", "ko", "yue",
	"all_zh", "all_ja", "all_ko", "all_yue",
}

// ValidateLanguage validates an optional text_lang value.
func ValidateLanguage(lang string) (string, error) {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		return "", nil
	}
	for _, allowed := range SupportedLanguages {
		if lang == allowed {
			return lang, nil
		}
	}
	return "", fmt.Errorf("unsupported text_lang: %q", lang)
}

// Segmenter splits text into low-latency sentence segments without bisecting English words.
type Segmenter struct {
	FirstMin  int
	FirstMax  int
	ChunkMin  int
	ChunkMax  int
	TailSlack int
}

// NewSegmenter returns a Segmenter with Siyin's tuned defaults when fields are zero.
func NewSegmenter(firstMin, firstMax, chunkMin, chunkMax, tailSlack int) *Segmenter {
	if firstMin <= 0 {
		firstMin = 20
	}
	if firstMax <= 0 {
		firstMax = 40
	}
	if chunkMin <= 0 {
		chunkMin = 36
	}
	if chunkMax <= 0 {
		chunkMax = 48
	}
	if tailSlack < 0 {
		tailSlack = 8
	}
	return &Segmenter{
		FirstMin:  firstMin,
		FirstMax:  firstMax,
		ChunkMin:  chunkMin,
		ChunkMax:  chunkMax,
		TailSlack: tailSlack,
	}
}

func isSentEnd(r rune) bool {
	switch r {
	case '。', '！', '？', '；', '!', '?', ';', '\n':
		return true
	}
	return false
}

func isSoftCut(r rune) bool {
	switch r {
	case '，', ',', '、', ' ':
		return true
	}
	return false
}

func isASCIIAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

func isCJK(r rune) bool {
	return (r >= 0x3400 && r <= 0x9FFF) || unicode.Is(unicode.Han, r)
}

func (s *Segmenter) findCut(runes []rune, minLen, maxLen int) int {
	limit := min(maxLen, len(runes))
	cut := 0
	for i := 0; i < limit; i++ {
		if isSentEnd(runes[i]) && (i+1) >= minLen {
			cut = i + 1
		}
	}
	if cut > 0 {
		return cut
	}
	for i := limit - 1; i >= minLen-1 && i >= 0; i-- {
		if isSoftCut(runes[i]) {
			return i + 1
		}
	}
	if len(runes) >= maxLen {
		return maxLen
	}
	return 0
}

// Split segments text into ordered trimmed chunks.
func (s *Segmenter) Split(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	rest := []rune(text)
	var parts []string
	first := true
	for len(rest) > 0 {
		minLen, maxLen := s.ChunkMin, s.ChunkMax
		if first {
			minLen, maxLen = s.FirstMin, s.FirstMax
		}
		if len(rest) <= maxLen+s.TailSlack || len(rest) < minLen {
			parts = append(parts, string(rest))
			break
		}
		cut := s.findCut(rest, minLen, maxLen)
		// Avoid splitting inside an ASCII/English word.
		if cut > 0 && cut < len(rest) && isASCIIAlnum(rest[cut-1]) && isASCIIAlnum(rest[cut]) {
			best := 0
			for i := cut - 1; i > 0; i-- {
				if unicode.IsSpace(rest[i]) {
					best = i + 1
					break
				}
				if isCJK(rest[i-1]) && isASCIIAlnum(rest[i]) {
					best = i
					break
				}
			}
			if best > 0 {
				cut = best
			}
		}
		if cut <= 0 {
			parts = append(parts, string(rest))
			break
		}
		if seg := strings.TrimSpace(string(rest[:cut])); seg != "" {
			parts = append(parts, seg)
		}
		rest = []rune(strings.TrimSpace(string(rest[cut:])))
		first = false
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
