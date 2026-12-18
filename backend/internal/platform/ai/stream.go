package ai

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// streamParseResult is the incrementally parsed view of a partially received
// JSON answer envelope.
type streamParseResult struct {
	Answer            string
	AnswerStarted     bool
	Grounded          *bool
	NeedHuman         *bool
	Confidence        *float64
	CitedFAQIDs       []string
	CitationsComplete bool
}

type jsonStreamParser struct {
	s   string
	pos int
}

func (p *jsonStreamParser) eof() bool  { return p.pos >= len(p.s) }
func (p *jsonStreamParser) peek() byte { return p.s[p.pos] }
func (p *jsonStreamParser) consume(c byte) bool {
	if p.pos < len(p.s) && p.s[p.pos] == c {
		p.pos++
		return true
	}
	return false
}

func (p *jsonStreamParser) skipWS() {
	for p.pos < len(p.s) {
		switch p.s[p.pos] {
		case ' ', '\t', '\r', '\n':
			p.pos++
		default:
			return
		}
	}
}

// parseAnswerStream extracts whatever is already available from a (possibly
// incomplete) JSON object shaped like:
//
//	{"grounded":true,"need_human":false,"confidence":0.9,"cited_faq_ids":["faq-1"],"answer":"..."}
//
// The answer prompt asks the model to emit the decision fields before "answer"
// so callers can decide whether to forward streamed text before it arrives.
// Incomplete input simply yields the fields that are already complete.
func parseAnswerStream(raw string) streamParseResult {
	var res streamParseResult
	p := &jsonStreamParser{s: raw}
	i := strings.IndexByte(raw, '{')
	if i < 0 {
		return res
	}
	p.pos = i
	if !p.consume('{') {
		return res
	}
	for {
		p.skipWS()
		if p.eof() {
			return res
		}
		if p.peek() == ',' {
			p.pos++
			continue
		}
		if p.peek() == '}' {
			return res
		}
		key, ok := p.parseString()
		if !ok {
			return res
		}
		p.skipWS()
		if !p.consume(':') {
			return res
		}
		p.skipWS()
		switch key {
		case "answer":
			val, started, complete := p.parseStringPrefix()
			res.Answer = val
			res.AnswerStarted = started
			if !complete {
				return res
			}
		case "grounded":
			v, complete := p.parseBool()
			if !complete {
				return res
			}
			res.Grounded = &v
		case "need_human":
			v, complete := p.parseBool()
			if !complete {
				return res
			}
			res.NeedHuman = &v
		case "confidence":
			v, complete := p.parseNumber()
			if !complete {
				return res
			}
			res.Confidence = &v
		case "cited_faq_ids":
			ids, complete := p.parseStringArrayPrefix()
			res.CitedFAQIDs = ids
			res.CitationsComplete = complete
			if !complete {
				return res
			}
		default:
			if !p.skipValue() {
				return res
			}
		}
	}
}

// parseStringArrayPrefix decodes a JSON array of strings that may still be
// growing. Only complete elements are returned. A missing closing bracket
// leaves complete=false so callers never act on a partial citation list.
func (p *jsonStreamParser) parseStringArrayPrefix() ([]string, bool) {
	if p.eof() || p.peek() != '[' {
		return nil, false
	}
	p.pos++
	out := []string{}
	for {
		p.skipWS()
		if p.eof() {
			return out, false
		}
		if p.peek() == ']' {
			p.pos++
			return out, true
		}
		if p.peek() == ',' {
			p.pos++
			continue
		}
		if p.peek() != '"' {
			return out, false
		}
		value, started, complete := p.parseStringPrefix()
		if !started || !complete {
			return out, false
		}
		out = append(out, value)
	}
}

// parseString parses a complete JSON string (used for object keys).
func (p *jsonStreamParser) parseString() (string, bool) {
	if p.eof() || p.peek() != '"' {
		return "", false
	}
	p.pos++
	var b strings.Builder
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if c == '"' {
			p.pos++
			return b.String(), true
		}
		if c == '\\' {
			dec, n, ok, complete := decodeJSONEscape(p.s[p.pos:])
			if !complete || !ok {
				return "", false
			}
			b.WriteString(dec)
			p.pos += n
			continue
		}
		b.WriteByte(c)
		p.pos++
	}
	return "", false
}

// parseStringPrefix decodes a JSON string value that may still be growing.
// It returns the decoded prefix seen so far and whether the closing quote has
// been reached.
func (p *jsonStreamParser) parseStringPrefix() (out string, started bool, complete bool) {
	if p.eof() || p.peek() != '"' {
		return "", false, false
	}
	p.pos++
	var b strings.Builder
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if c == '"' {
			p.pos++
			return b.String(), true, true
		}
		if c == '\\' {
			dec, n, ok, escComplete := decodeJSONEscape(p.s[p.pos:])
			if !escComplete || !ok {
				return b.String(), true, false
			}
			b.WriteString(dec)
			p.pos += n
			continue
		}
		if c < utf8.RuneSelf {
			b.WriteByte(c)
			p.pos++
			continue
		}
		r, size := utf8.DecodeRuneInString(p.s[p.pos:])
		if r == utf8.RuneError && size == 1 {
			// A multi-byte character split across stream chunks: stop here and
			// let the next fragment complete it instead of emitting broken bytes.
			return b.String(), true, false
		}
		b.WriteString(p.s[p.pos : p.pos+size])
		p.pos += size
	}
	return b.String(), true, false
}

func (p *jsonStreamParser) parseBool() (bool, bool) {
	rest := p.s[p.pos:]
	switch {
	case strings.HasPrefix(rest, "true"):
		p.pos += 4
		return true, true
	case strings.HasPrefix(rest, "false"):
		p.pos += 5
		return false, true
	default:
		return false, false
	}
}

func (p *jsonStreamParser) parseNumber() (float64, bool) {
	start := p.pos
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if (c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.' || c == 'e' || c == 'E' {
			p.pos++
			continue
		}
		break
	}
	// Wait for a delimiter before trusting the digits: the number may still be growing.
	if p.pos == start || p.pos >= len(p.s) {
		return 0, false
	}
	f, err := strconv.ParseFloat(p.s[start:p.pos], 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// skipValue advances past one complete JSON value of any type.
func (p *jsonStreamParser) skipValue() bool {
	if p.eof() {
		return false
	}
	switch p.peek() {
	case '"':
		_, ok := p.parseString()
		return ok
	case '{', '[':
		return p.skipComposite()
	default:
		start := p.pos
		for p.pos < len(p.s) {
			c := p.s[p.pos]
			if c == ',' || c == '}' || c == ']' || c == ' ' || c == '\n' || c == '\r' || c == '\t' {
				break
			}
			p.pos++
		}
		// A bare literal is only complete once its delimiter is visible.
		return p.pos > start && p.pos < len(p.s)
	}
}

func (p *jsonStreamParser) skipComposite() bool {
	var stack []byte
	switch p.peek() {
	case '{':
		stack = append(stack, '}')
	case '[':
		stack = append(stack, ']')
	}
	p.pos++
	inStr, esc := false, false
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		p.pos++
		if inStr {
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			stack = append(stack, '}')
		case '[':
			stack = append(stack, ']')
		case '}', ']':
			if len(stack) == 0 || stack[len(stack)-1] != c {
				return false
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return true
			}
		}
	}
	return false
}

// decodeJSONEscape decodes one JSON escape sequence starting at the backslash.
// complete is false when more input is needed to finish the sequence.
func decodeJSONEscape(s string) (out string, consumed int, ok bool, complete bool) {
	if len(s) < 2 {
		return "", 0, false, false
	}
	switch s[1] {
	case '"':
		return `"`, 2, true, true
	case '\\':
		return `\`, 2, true, true
	case '/':
		return `/`, 2, true, true
	case 'b':
		return "\b", 2, true, true
	case 'f':
		return "\f", 2, true, true
	case 'n':
		return "\n", 2, true, true
	case 'r':
		return "\r", 2, true, true
	case 't':
		return "\t", 2, true, true
	case 'u':
		if len(s) < 6 {
			return "", 0, false, false
		}
		r, err := strconv.ParseUint(s[2:6], 16, 32)
		if err != nil {
			return "", 0, false, false
		}
		rr := rune(r)
		if utf16.IsSurrogate(rr) {
			// Surrogate pairs arrive as two \u escapes; wait for the second half.
			if len(s) < 12 || s[6] != '\\' || s[7] != 'u' {
				return "", 0, false, false
			}
			r2, err := strconv.ParseUint(s[8:12], 16, 32)
			if err != nil {
				return "", 0, false, false
			}
			dec := utf16.DecodeRune(rr, rune(r2))
			if dec == utf8.RuneError {
				return "", 0, false, false
			}
			return string(dec), 12, true, true
		}
		return string(rr), 6, true, true
	default:
		return "", 0, false, false
	}
}
