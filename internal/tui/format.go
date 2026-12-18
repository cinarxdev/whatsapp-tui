package tui

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
	"github.com/rivo/uniseg"
)

type decoration struct {
	italic, strike, code bool
	url                  string
}

type span struct {
	text          string
	bold, mention bool
	decoration
}

func word(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_'
}

func urlAt(s string) string {
	if !strings.HasPrefix(s, "https://") && !strings.HasPrefix(s, "http://") {
		return ""
	}
	url := strings.TrimRight(linkPattern.FindString(s), ".,;!?…\"'")
	if extra := strings.Count(url, ")") - strings.Count(url, "("); extra > 0 {
		url = url[:len(url)-min(extra, len(url)-len(strings.TrimRight(url, ")")))]
	}
	if strings.HasSuffix(url, "://") {
		return ""
	}
	return url
}

func parseSpans(text string, names []string) []span {
	text = clean(text)
	var spans []span
	plain := 0
	emit := func(start, end int, v span) {
		if start > plain {
			spans = append(spans, span{text: text[plain:start]})
		}
		spans = append(spans, v)
		plain = end
	}
	for i := 0; i < len(text); {
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		ch, size := utf8.DecodeRuneInString(text[i:])
		start := i
		i += size
		if word(before) {
			continue
		}
		if url := urlAt(text[start:]); url != "" {
			i = start + len(url)
			emit(start, i, span{text: url, decoration: decoration{url: url}})
			continue
		}
		if ch == '@' {
			best := ""
			for _, name := range names {
				name = strings.TrimPrefix(name, "@")
				if len(name) > len(best) && strings.HasPrefix(text[i:], name) {
					after, _ := utf8.DecodeRuneInString(text[i+len(name):])
					if !word(after) {
						best = name
					}
				}
			}
			if best != "" {
				i += len(best)
				emit(start, i, span{text: text[start:i], bold: true, mention: true})
			}
			continue
		}
		if !strings.ContainsRune("*_~\x60", ch) {
			continue
		}
		mark := string(ch)
		fence := strings.HasPrefix(text[start:], "\x60\x60\x60")
		if fence {
			mark = "\x60\x60\x60"
			i = start + 3
		}
		first, _ := utf8.DecodeRuneInString(text[i:])
		if !fence && unicode.IsSpace(first) {
			continue
		}
		tail := text[i:]
		pos := strings.Index(tail, mark)
		if pos <= 0 || !fence && strings.Contains(tail[:pos], "\n") {
			continue
		}
		end := i + pos + len(mark)
		last, _ := utf8.DecodeLastRuneInString(tail[:pos])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if word(after) || !fence && unicode.IsSpace(last) {
			continue
		}
		body := tail[:pos]
		if fence {
			body = strings.TrimSuffix(strings.TrimPrefix(body, "\n"), "\n")
		}
		emit(start, end, span{text: body, bold: ch == '*', decoration: decoration{italic: ch == '_', strike: ch == '~', code: ch == '\x60'}})
		i = end
	}
	if plain < len(text) {
		spans = append(spans, span{text: text[plain:]})
	}
	return spans
}

var listPrefix = regexp.MustCompile(`^([0-9]+\. |[->] )`)

type glyph struct {
	style *span
	text  string
	w     int
}

func (b *bubble) formatted(msg wacli.Message, t theme) {
	var line []glyph
	flush := func() {
		prefix, indent := "", ""
		if len(line) > 0 && !line[0].style.code {
			prefix = listPrefix.FindString(line[0].style.text)
			if prefix != "" && width(prefix)+2 <= b.limit && len(line) >= len(prefix) {
				line = line[len(prefix):]
				switch prefix {
				case "- ":
					prefix = "• "
				case "> ":
					prefix = "│ "
				}
				indent = strings.Repeat(" ", width(prefix))
				if prefix == "│ " {
					indent = prefix
				}
			} else {
				prefix = ""
			}
		}
		for {
			r := row{}
			r.add(prefix, t.muted, "", false)
			end, space, used := 0, -1, r.w
			for end < len(line) && used+line[end].w <= b.limit {
				if line[end].text == " " && !line[end].style.code {
					space = end
				}
				used += line[end].w
				end++
			}
			skip := 0
			if end < len(line) {
				if line[end].text == " " && !line[end].style.code {
					skip = 1
				} else if space > 0 {
					end = space
					skip = 1
				}
				if end == 0 {
					end = 1
					skip = 0
				}
			}
			for i := 0; i < end; {
				v := line[i].style
				var part strings.Builder
				for i < end && line[i].style == v {
					part.WriteString(line[i].text)
					i++
				}
				fg := t.text
				if v.mention {
					fg = t.member(msg.SenderJID)
				}
				if v.url != "" {
					fg = t.blue
				}
				r.add(part.String(), fg, "", v.bold)
				r.parts[len(r.parts)-1].decoration = v.decoration
			}
			b.push(r)
			line = line[end+skip:]
			if len(line) == 0 {
				break
			}
			prefix = indent
		}
	}
	for _, v := range parseSpans(msg.Text, msg.Mentions) {
		for j, part := range strings.Split(v.text, "\n") {
			if j > 0 {
				flush()
			}
			style := v
			style.text = part
			g := uniseg.NewGraphemes(part)
			for g.Next() {
				line = append(line, glyph{&style, g.Str(), width(g.Str())})
			}
		}
	}
	flush()
}
