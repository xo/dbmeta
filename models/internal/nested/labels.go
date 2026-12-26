package nested

import "strings"

// Labels reads the labels of an enum from the text of its type after the name, such as
// ('a', 'it”s') of DuckDB and ('a' = 1, 'b' = 2) of ClickHouse. A quote inside a label is
// written twice, or after a backslash when backslash is set. The number of a label is left
// out. The result is false for a text that is no such list.
func Labels(text string, backslash bool) ([]string, bool) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "(") || !strings.HasSuffix(text, ")") {
		return nil, false
	}
	text = text[1 : len(text)-1]
	var labels []string
	for {
		text = strings.TrimSpace(text)
		if !strings.HasPrefix(text, "'") {
			return nil, false
		}
		var b strings.Builder
		end := -1
		for i := 1; i < len(text) && end < 0; i++ {
			switch c := text[i]; {
			case backslash && c == '\\' && i+1 < len(text):
				i++
				b.WriteByte(unescape(text[i]))
			case c == '\'' && i+1 < len(text) && text[i+1] == '\'':
				i++
				b.WriteByte(c)
			case c == '\'':
				end = i + 1
			default:
				b.WriteByte(c)
			}
		}
		if end < 0 {
			return nil, false
		}
		labels = append(labels, b.String())
		text = strings.TrimSpace(text[end:])
		if number, ok := strings.CutPrefix(text, "="); ok {
			text = strings.TrimLeft(number, " -0123456789")
		}
		if text == "" {
			return labels, true
		}
		if text[0] != ',' {
			return nil, false
		}
		text = text[1:]
	}
}

// unescape gives the character that a letter after a backslash means.
func unescape(c byte) byte {
	switch c {
	case 'n':
		return '\n'
	case 't':
		return '\t'
	case 'r':
		return '\r'
	case 'b':
		return '\b'
	case 'f':
		return '\f'
	case '0':
		return 0
	}
	return c
}
