package knowledge

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type chunkDraft struct {
	Heading   string
	Content   string
	CharCount int
}

type sourceBlock struct {
	Heading string
	Text    string
}

var markdownHeadingRe = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*#*$`)

// ChunkDocument is a deterministic, dependency-free paragraph/heading chunker
// for pasted text and extracted web pages. It prefers paragraph boundaries,
// merges adjacent paragraphs up to the configured size, and only uses overlap
// when a single paragraph itself has to be split.
func ChunkDocument(raw string, maxRunes, overlapRunes int) []chunkDraft {
	if maxRunes < 100 {
		maxRunes = 600
	}
	if overlapRunes < 0 || overlapRunes >= maxRunes {
		overlapRunes = 0
	}
	raw = strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(raw, "\n")
	blocks := make([]sourceBlock, 0, 8)
	heading := ""
	pending := make([]string, 0, 4)
	flushBlock := func() {
		text := strings.TrimSpace(strings.Join(pending, "\n"))
		pending = pending[:0]
		if text != "" {
			blocks = append(blocks, sourceBlock{Heading: heading, Text: text})
		}
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flushBlock()
			continue
		}
		if m := markdownHeadingRe.FindStringSubmatch(trimmed); m != nil {
			flushBlock()
			heading = strings.TrimSpace(m[1])
			continue
		}
		pending = append(pending, line)
	}
	flushBlock()

	out := make([]chunkDraft, 0, len(blocks))
	appendChunk := func(h, body string) {
		body = strings.TrimSpace(body)
		if body == "" {
			return
		}
		content := body
		if h != "" {
			content = h + "\n" + body
		}
		content = strings.TrimSpace(content)
		if content == "" {
			return
		}
		out = append(out, chunkDraft{Heading: h, Content: content, CharCount: utf8.RuneCountInString(content)})
	}

	currentHeading := ""
	var buf strings.Builder
	bodyLimit := func(h string) int {
		limit := maxRunes
		if h != "" {
			limit -= utf8.RuneCountInString(h) + 1
		}
		if limit < 100 {
			limit = 100
		}
		return limit
	}
	flush := func() {
		if buf.Len() > 0 {
			appendChunk(currentHeading, buf.String())
			buf.Reset()
		}
	}
	for _, block := range blocks {
		if block.Heading != currentHeading {
			flush()
			currentHeading = block.Heading
		}
		limit := bodyLimit(currentHeading)
		runes := []rune(block.Text)
		if len(runes) > limit {
			flush()
			step := limit - overlapRunes
			if step < 1 {
				step = limit
			}
			for start := 0; start < len(runes); start += step {
				end := start + limit
				if end > len(runes) {
					end = len(runes)
				}
				appendChunk(currentHeading, string(runes[start:end]))
				if end == len(runes) {
					break
				}
			}
			continue
		}
		projected := len([]rune(buf.String())) + len(runes) + 2
		if buf.Len() > 0 && projected > limit {
			flush()
		}
		if buf.Len() > 0 {
			buf.WriteString("\n\n")
		}
		buf.WriteString(block.Text)
	}
	flush()
	return out
}
