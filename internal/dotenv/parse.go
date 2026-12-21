// Package dotenv parses KEY=VALUE files and finds the one that applies.
package dotenv

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Pair is one KEY=VALUE entry, in file order.
type Pair struct {
	Key   string
	Value string
}

var keyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

// Parse reads a dotenv file. Supported:
//
//	KEY=value            # trailing comments after whitespace
//	export KEY=value
//	KEY="double \"quoted\"\nwith escapes"   (may span lines)
//	KEY='single quoted, literal'           (may span lines)
//	KEY=                                    (empty value)
//
// $NAME and ${NAME} expand, except in single quotes, from earlier lines
// first and then with lookup. Commands are never run: $(cmd) stays as is.
func Parse(r io.Reader, lookup func(string) string) ([]Pair, error) {
	br := bufio.NewReader(r)
	if bom, _ := br.Peek(3); string(bom) == "\ufeff" {
		_, _ = br.Discard(3)
	}
	seen := map[string]string{}
	get := func(k string) string {
		if v, ok := seen[k]; ok {
			return v
		}
		return lookup(k)
	}
	var pairs []Pair
	lineNo := 0
	for {
		line, err := readLine(br)
		if err == io.EOF && line == "" {
			break
		}
		lineNo++
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			if err == io.EOF {
				break
			}
			continue
		}
		if rest, ok := strings.CutPrefix(trimmed, "export"); ok && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			trimmed = strings.TrimSpace(rest)
		}
		eq := strings.IndexByte(trimmed, '=')
		if eq < 0 {
			return nil, fmt.Errorf("line %d: expected KEY=VALUE", lineNo)
		}
		key := strings.TrimSpace(trimmed[:eq])
		if !keyRe.MatchString(key) {
			return nil, fmt.Errorf("line %d: invalid key %q", lineNo, key)
		}
		rest := strings.TrimLeft(trimmed[eq+1:], " \t")
		val, consumed, perr := parseValue(rest, br, get)
		if perr != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, perr)
		}
		lineNo += consumed
		seen[key] = val
		pairs = append(pairs, Pair{Key: key, Value: val})
		if err == io.EOF {
			break
		}
	}
	return pairs, nil
}

func readLine(br *bufio.Reader) (string, error) {
	s, err := br.ReadString('\n')
	s = strings.TrimRight(s, "\r\n")
	return s, err
}

// parseValue parses the value part; for quoted values that span lines it
// keeps reading from br. consumed is the number of extra lines read.
func parseValue(s string, br *bufio.Reader, get func(string) string) (string, int, error) {
	if s == "" {
		return "", 0, nil
	}
	switch s[0] {
	case '\'', '"':
		q := s[0]
		buf := s[1:]
		consumed := 0
		for {
			if end, ok := findClose(buf, q); ok {
				body := buf[:end]
				if q == '"' {
					body = expand(body, true, get)
				}
				return body, consumed, nil
			}
			next, err := readLine(br)
			if err != nil && next == "" {
				return "", consumed, fmt.Errorf("unterminated %c quote", q)
			}
			consumed++
			buf += "\n" + next
		}
	default:
		// Unquoted: strip " #comment" and surrounding whitespace.
		if i := strings.Index(s, " #"); i >= 0 {
			s = s[:i]
		}
		if i := strings.Index(s, "\t#"); i >= 0 {
			s = s[:i]
		}
		return expand(strings.TrimSpace(s), false, get), 0, nil
	}
}

func findClose(s string, q byte) (int, bool) {
	for i := 0; i < len(s); i++ {
		if q == '"' && s[i] == '\\' {
			i++
			continue
		}
		if s[i] == q {
			return i, true
		}
	}
	return 0, false
}

var refRe = regexp.MustCompile(`^\$(?:([A-Za-z_][A-Za-z0-9_]*)|\{([A-Za-z_][A-Za-z0-9_]*)\})`)

// expand replaces $NAME and ${NAME}, and with escapes also \n, \t, \r, \",
// \\ and \$. A "$" that does not start a name stays as it is.
func expand(s string, escapes bool, get func(string) string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '$' {
			if m := refRe.FindStringSubmatch(s[i:]); m != nil {
				b.WriteString(get(m[1] + m[2]))
				i += len(m[0]) - 1
				continue
			}
		}
		if s[i] != '\\' || !escapes || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case '"', '\\', '$':
			b.WriteByte(s[i])
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
