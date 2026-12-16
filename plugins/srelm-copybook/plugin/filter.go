package main

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	MinStrokeLimit     = 10
	MaxStrokeLimit     = 30
	DefaultStrokeLimit = 18
)

var biliEmotePattern = regexp.MustCompile(`\[[^\[\]\r\n]{1,24}\]`)

type FilteredChar struct {
	Char     string `json:"char"`
	Kind     string `json:"kind"`     // "hanzi" | "ascii" | "punct"
	Writable bool   `json:"writable"` // false for punct
	Strokes  int    `json:"strokes,omitempty"`
}

func clampStrokeLimit(limit int) int {
	if limit < MinStrokeLimit {
		return DefaultStrokeLimit
	}
	if limit > MaxStrokeLimit {
		return MaxStrokeLimit
	}
	return limit
}

// FilterDanmakuText cleans a raw danmaku string according to user rules:
// 1. Removes Bilibili bracket emotes (e.g. [doge]), whitespace, and Emoji/symbols.
// 2. Keeps Hanzi present in the stroke catalog with strokes <= maxStrokes.
// 3. Keeps English letters (A-Za-z) and Arabic digits (0-9) as writable characters.
// 4. Keeps punctuation as non-writable display-only characters (not counted toward target).
func FilterDanmakuText(raw string, maxStrokes int, catalog *StrokeCatalog) []FilteredChar {
	maxStrokes = clampStrokeLimit(maxStrokes)
	if catalog == nil {
		catalog = DefaultStrokeCatalog()
	}

	cleaned := biliEmotePattern.ReplaceAllString(raw, "")
	if strings.TrimSpace(cleaned) == "" {
		return nil
	}

	var out []FilteredChar
	consecutivePunct := 0
	for _, r := range cleaned {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			continue
		}
		// Normalize fullwidth ASCII letters and digits
		if r >= 'Ａ' && r <= 'Ｚ' {
			r = 'A' + (r - 'Ａ')
		} else if r >= 'ａ' && r <= 'ｚ' {
			r = 'a' + (r - 'ａ')
		} else if r >= '０' && r <= '９' {
			r = '0' + (r - '０')
		}

		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			consecutivePunct = 0
			out = append(out, FilteredChar{
				Char:     string(r),
				Kind:     "ascii",
				Writable: true,
			})
			continue
		}

		if unicode.Is(unicode.Han, r) {
			strokes, ok := catalog.StrokeCount(r)
			if !ok || strokes <= 0 || strokes > maxStrokes {
				// Rare Hanzi or exceeds stroke limit: drop without counting
				continue
			}
			consecutivePunct = 0
			out = append(out, FilteredChar{
				Char:     string(r),
				Kind:     "hanzi",
				Writable: true,
				Strokes:  strokes,
			})
			continue
		}

		if isAllowedPunctuation(r) {
			if consecutivePunct >= 2 {
				continue
			}
			consecutivePunct++
			out = append(out, FilteredChar{
				Char:     string(r),
				Kind:     "punct",
				Writable: false,
			})
		}
	}
	return out
}

func isAllowedPunctuation(r rune) bool {
	switch r {
	case '，', '。', '！', '？', '、', '；', '：',
		'“', '”', '‘', '’', '（', '）', '【', '】', '《', '》',
		'—', '…', '·', '～',
		',', '.', '!', '?', ';', ':', '"', '\'', '(', ')', '-', '~', '/':
		return true
	default:
		return false
	}
}
