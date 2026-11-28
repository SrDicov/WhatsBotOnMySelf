package addons

import (
	"fmt"
	"image/color"
	"strings"

	"golang.org/x/image/font"
)

type occLine struct {
	Text  string
	Width int
}

func occWrapText(face font.Face, size int, text string, maxWidth int) []occLine {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	spaceW := occMeasure(face, size, " ")
	var lines []occLine
	for _, para := range strings.Split(text, "\n") {
		para = strings.TrimRight(para, " ")
		if para == "" {
			lines = append(lines, occLine{})
			continue
		}
		cur := ""
		curW := 0
		for _, word := range strings.Fields(para) {
			wW := occMeasure(face, size, word)
			if cur != "" {
				if curW+spaceW+wW <= maxWidth {
					cur += " " + word
					curW += spaceW + wW
					continue
				}
				lines = append(lines, occLine{Text: cur, Width: curW})
				cur, curW = "", 0
			}
			if wW > maxWidth {
				chunks := occBreakLongWord(face, size, word, maxWidth)
				for i, ch := range chunks {
					if i == len(chunks)-1 {
						cur, curW = ch, occMeasure(face, size, ch)
					} else {
						lines = append(lines, occLine{Text: ch, Width: occMeasure(face, size, ch)})
					}
				}
				continue
			}
			cur, curW = word, wW
		}
		if cur != "" {
			lines = append(lines, occLine{Text: cur, Width: curW})
		}
	}
	if len(lines) == 0 {
		lines = append(lines, occLine{})
	}
	return lines
}

func occBreakLongWord(face font.Face, size int, word string, maxWidth int) []string {
	var out []string
	var cur []rune
	for _, r := range []rune(word) {
		cand := string(append(cur, r))
		if len(cur) > 0 && occMeasure(face, size, cand) > maxWidth {
			out = append(out, string(cur))
			cur = []rune{r}
			continue
		}
		cur = append(cur, r)
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	if len(out) == 0 {
		out = []string{word}
	}
	return out
}

func occEllipsize(face font.Face, size int, text string, maxWidth int) string {
	if face == nil || occMeasure(face, size, text) <= maxWidth {
		return text
	}
	r := []rune(text)
	for len(r) > 0 {
		r = r[:len(r)-1]
		cand := string(r) + "…"
		if occMeasure(face, size, cand) <= maxWidth {
			return cand
		}
	}
	return "…"
}

func occFormatDuration(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func occAvatarColor(name string) color.NRGBA {
	palette := []color.NRGBA{
		{0x6a, 0x71, 0x75, 0xff},
		{0x00, 0x7a, 0x64, 0xff},
		{0x02, 0x77, 0x8e, 0xff},
		{0x7c, 0x5d, 0x4e, 0xff},
		{0x5e, 0x4e, 0x7c, 0xff},
		{0x4e, 0x7c, 0x5e, 0xff},
	}
	var h uint32 = 2166136261
	for _, r := range name {
		h ^= uint32(r)
		h *= 16777619
	}
	return palette[int(h)%len(palette)]
}

func occInitial(name string) string {
	name = strings.TrimSpace(name)
	for _, r := range name {
		return strings.ToUpper(string(r))
	}
	return "~"
}
