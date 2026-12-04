package tools

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

func propertyPair(line string) (string, string, bool) {
	line = strings.TrimLeft(line, " \t\f")
	if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
		return "", "", false
	}
	escaped := false
	for i, c := range line {
		if !escaped && (c == '=' || c == ':' || c == ' ' || c == '\t' || c == '\f') {
			rest := strings.TrimLeft(line[i:], " \t\f")
			if strings.HasPrefix(rest, "=") || strings.HasPrefix(rest, ":") {
				rest = rest[1:]
			}
			return line[:i], strings.TrimLeft(rest, " \t\f"), true
		}
		if c == '\\' {
			escaped = !escaped
		} else {
			escaped = false
		}
	}
	return line, "", true
}
func Unescape(value string) (string, error) {
	var out strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] != '\\' {
			out.WriteByte(value[i])
			continue
		}
		i++
		if i >= len(value) {
			return "", errors.New("MC_CONFIG_INVALID")
		}
		switch value[i] {
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case 't':
			out.WriteByte('\t')
		case 'f':
			out.WriteByte('\f')
		case 'u':
			if i+4 >= len(value) {
				return "", errors.New("MC_CONFIG_INVALID")
			}
			n, e := strconv.ParseUint(value[i+1:i+5], 16, 16)
			if e != nil {
				return "", errors.New("MC_CONFIG_INVALID")
			}
			i += 4
			r := rune(n)
			if r >= 0xD800 && r <= 0xDBFF {
				if i+6 >= len(value) || value[i+1:i+3] != "\\u" {
					return "", errors.New("MC_CONFIG_INVALID")
				}
				next, e := strconv.ParseUint(value[i+3:i+7], 16, 16)
				if e != nil || next < 0xDC00 || next > 0xDFFF {
					return "", errors.New("MC_CONFIG_INVALID")
				}
				r = utf16.DecodeRune(r, rune(next))
				i += 6
			} else if r >= 0xDC00 && r <= 0xDFFF {
				return "", errors.New("MC_CONFIG_INVALID")
			}
			out.WriteRune(r)
		default:
			out.WriteByte(value[i])
		}
	}
	if !utf8.ValidString(out.String()) {
		return "", errors.New("MC_CONFIG_INVALID")
	}
	return out.String(), nil
}
func logicalLines(data []byte) []string {
	var result []string
	pending := ""
	continued := false
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n")
	for _, line := range strings.Split(text, "\n") {
		if continued {
			line = pending + strings.TrimLeft(line, " \t\f")
			pending = ""
		} else if trimmed := strings.TrimLeft(line, " \t\f"); strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "!") {
			result = append(result, line)
			continue
		}
		count := 0
		for i := len(line) - 1; i >= 0 && line[i] == '\\'; i-- {
			count++
		}
		if count%2 == 1 {
			pending = line[:len(line)-1]
			continued = true
			continue
		}
		continued = false
		result = append(result, line)
	}
	if continued {
		result = append(result, pending)
	}
	return result
}
func Parse(data []byte) (map[string]string, error) {
	if len(data) > 65536 || !utf8.Valid(data) {
		return nil, errors.New("MC_CONFIG_INVALID")
	}
	values := map[string]string{}
	for _, line := range logicalLines(data) {
		key, value, ok := propertyPair(line)
		if !ok {
			continue
		}
		k, e := Unescape(key)
		if e != nil {
			return nil, e
		}
		v, e := Unescape(value)
		if e != nil {
			return nil, e
		}
		values[k] = v
	}
	return values, nil
}
func Escape(value string) string {
	var out strings.Builder
	for _, r := range value {
		switch r {
		case '\\':
			out.WriteString("\\\\")
		case '\n':
			out.WriteString("\\n")
		case '\r':
			out.WriteString("\\r")
		case '\t':
			out.WriteString("\\t")
		default:
			if r < 32 || r > 126 {
				for _, v := range utf16.Encode([]rune{r}) {
					fmt.Fprintf(&out, "\\u%04x", v)
				}
			} else {
				out.WriteRune(r)
			}
		}
	}
	return out.String()
}
func Patch(data []byte, changes map[string]string) ([]byte, error) {
	if _, e := Parse(data); e != nil {
		return nil, e
	}
	seen := map[string]bool{}
	lines := []string{}
	for _, line := range logicalLines(data) {
		key, _, ok := propertyPair(line)
		if ok {
			k, e := Unescape(key)
			if e != nil {
				return nil, e
			}
			if value, changed := changes[k]; changed {
				if !seen[k] {
					lines = append(lines, k+"="+Escape(value))
					seen[k] = true
				}
				continue
			}
		}
		lines = append(lines, line)
	}
	keys := make([]string, 0, len(changes))
	for key := range changes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !seen[key] {
			lines = append(lines, key+"="+Escape(changes[key]))
		}
	}
	result := []byte(strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n")
	if len(result) > 65536 {
		return nil, errors.New("MC_CONFIG_INVALID")
	}
	return result, nil
}
func ValidateValues(values map[string]string) error {
	if len(values) < 1 || len(values) > len(Fields) {
		return errors.New("MC_CONFIG_INVALID")
	}
	for key, value := range values {
		found := false
		for _, f := range Fields {
			if f.Key != key {
				continue
			}
			found = true
			if strings.ContainsAny(value, "\x00\r") || key != "motd" && strings.Contains(value, "\n") {
				return errors.New("MC_CONFIG_INVALID")
			}
			switch f.Type {
			case "boolean":
				if value != "true" && value != "false" {
					return errors.New("MC_CONFIG_INVALID")
				}
			case "integer":
				n, e := strconv.Atoi(value)
				if e != nil || n < f.Min || n > f.Max {
					return errors.New("MC_CONFIG_INVALID")
				}
			case "select":
				matched := false
				for _, option := range f.Options {
					matched = matched || value == option
				}
				if !matched {
					return errors.New("MC_CONFIG_INVALID")
				}
			case "text":
				if utf8.RuneCountInString(value) > f.MaxLength || strings.Count(value, "\n") > 1 {
					return errors.New("MC_CONFIG_INVALID")
				}
			}
		}
		if !found {
			return errors.New("MC_PROPERTY_MANAGED")
		}
	}
	return nil
}
