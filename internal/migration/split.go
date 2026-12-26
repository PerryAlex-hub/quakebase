package migration

import (
	"regexp"
	"strings"
)

var dollarTag = regexp.MustCompile(`^\$([A-Za-z_][A-Za-z_0-9]*)?\$`)

func Split(sql string) []string {
	var statements []string
	start, hasCode := 0, false

	flush := func(end int) {
		if hasCode {
			statements = append(statements, strings.TrimSpace(sql[start:end]))
		}
		start, hasCode = end+1, false
	}

	for i := 0; i < len(sql); {
		rest := sql[i:]
		switch {
		case strings.HasPrefix(rest, "--"):
			i += until(rest, "\n", 0)
		case strings.HasPrefix(rest, "/*"):
			i += blockComment(rest)
		case rest[0] == '\'':
			escaped := i > 0 && (sql[i-1] == 'E' || sql[i-1] == 'e') && (i == 1 || !isWord(sql[i-2]))
			i += quoted(rest, escaped)
			hasCode = true
		case rest[0] == '"':
			i += quoted(rest, false)
			hasCode = true
		case rest[0] == '$' && (i == 0 || !isWord(sql[i-1])) && dollarTag.MatchString(rest):
			tag := dollarTag.FindString(rest)
			i += until(rest, tag, len(tag))
			hasCode = true
		case rest[0] == ';':
			flush(i)
			i++
		default:
			hasCode = hasCode || !strings.ContainsRune(" \t\r\n", rune(rest[0]))
			i++
		}
	}
	flush(len(sql))
	return statements
}

func until(s, end string, from int) int {
	at := strings.Index(s[from:], end)
	if at < 0 {
		return len(s)
	}
	return from + at + len(end)
}

func quoted(s string, escaped bool) int {
	for i := 1; i < len(s); i++ {
		if escaped && s[i] == '\\' {
			i++
		} else if s[i] == s[0] {
			return i + 1
		}
	}
	return len(s)
}

func blockComment(s string) int {
	depth := 0
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "/*"):
			depth++
			i += 2
		case strings.HasPrefix(s[i:], "*/"):
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return len(s)
}

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}
