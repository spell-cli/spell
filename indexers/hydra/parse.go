package hydra

import (
	"regexp"
	"strings"

	"spell/internal/spellbook"
)

// parsedHelp is the structured form of the captured Hydra help output.
type parsedHelp struct {
	synopsis string
	usage    []string
	args     []spellbook.Arg
	flags    []spellbook.Flag
	services string
}

var (
	// syntaxLineRe matches the single documented Hydra syntax line.
	syntaxLineRe = regexp.MustCompile(`^Syntax:\s*(.+)$`)
	// argLineRe matches the documented positional argument lines below the
	// option list: server, service, and OPT.
	argLineRe = regexp.MustCompile(`^ {2}(server|service|OPT)\s{2,}(\S.*)$`)
)

// optionSpec is one option token parsed from a Hydra option line.
type optionSpec struct {
	name string
	typ  string
}

// parseHelp extracts the syntax line, options, positional arguments, and
// supported services summary from sanitized Hydra help text.
func parseHelp(text string) parsedHelp {
	var parsed parsedHelp
	seenFlags := make(map[string]bool)
	inOptions := false
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, " ")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if m := syntaxLineRe.FindStringSubmatch(trimmed); m != nil {
			synopsis := strings.TrimSpace(m[1])
			if synopsis != "" {
				if parsed.synopsis == "" {
					parsed.synopsis = synopsis
				}
				parsed.usage = append(parsed.usage, synopsis)
			}
			continue
		}
		if !inOptions {
			if trimmed == "Options:" {
				inOptions = true
			}
			continue
		}
		if strings.HasPrefix(trimmed, "Supported services:") {
			parsed.services = strings.TrimSpace(strings.TrimPrefix(trimmed, "Supported services:"))
			inOptions = false
			continue
		}
		if strings.HasPrefix(line, "  -") {
			specs, description := parseOptionLine(strings.TrimLeft(line, " "))
			for _, spec := range specs {
				if spec.name == "" || seenFlags[spec.name] {
					continue
				}
				seenFlags[spec.name] = true
				typ := spec.typ
				if typ == "" {
					typ = "bool"
				}
				parsed.flags = append(parsed.flags, spellbook.Flag{
					Name:        spec.name,
					Type:        typ,
					Description: description,
					SingleDash:  true,
				})
			}
			continue
		}
		if m := argLineRe.FindStringSubmatch(line); m != nil {
			name := strings.ToLower(strings.TrimSpace(m[1]))
			seen := false
			for _, arg := range parsed.args {
				if arg.Name == name {
					seen = true
					break
				}
			}
			if !seen {
				parsed.args = append(parsed.args, spellbook.Arg{
					Name:        name,
					Description: strings.TrimSpace(m[2]),
				})
			}
		}
	}
	return parsed
}

// parseOptionLine parses one indented Hydra option line such as
// "-l LOGIN or -L FILE  login with LOGIN name, or load several logins from FILE"
// into every option it documents plus the shared description. Options are
// separated by "or" or "/" and may carry uppercase value placeholders.
func parseOptionLine(line string) ([]optionSpec, string) {
	var specs []optionSpec
	s := strings.TrimRight(line, " ")
	i := skipSpaces(s, 0)
	usedSlash := false
	for i < len(s) {
		i = skipSpaces(s, i)
		if i >= len(s) || s[i] != '-' {
			break
		}
		i++
		if i >= len(s) {
			break
		}
		name := string(s[i])
		i++
		// Check for an optional value placeholder such as PORT, FILE, or nsr.
		j := skipSpaces(s, i)
		typ := ""
		if j > i && j < len(s) {
			k := j
			for k < len(s) && s[k] != ' ' {
				k++
			}
			token := s[j:k]
			if isPlaceholder(token) {
				typ = token
				i = k
			}
		}
		specs = append(specs, optionSpec{name: name, typ: typ})

		i = skipSpaces(s, i)
		if i >= len(s) {
			break
		}
		if strings.HasPrefix(s[i:], "or ") {
			i += 2
			continue
		}
		if s[i] == '/' {
			usedSlash = true
			i++
			continue
		}
		break
	}
	// A slash group such as "-w / -W TIME" shares its trailing value
	// placeholder across the options in the group.
	if usedSlash && len(specs) > 1 {
		shared := ""
		for _, spec := range specs {
			if spec.typ != "" {
				shared = spec.typ
			}
		}
		if shared != "" {
			for idx := range specs {
				if specs[idx].typ == "" {
					specs[idx].typ = shared
				}
			}
		}
	}
	return specs, strings.TrimSpace(s[i:])
}

// isPlaceholder reports whether a token looks like an uppercase Hydra value
// placeholder or the special lowercase "nsr" charset placeholder.
func isPlaceholder(token string) bool {
	if token == "" {
		return false
	}
	if token == "nsr" {
		return true
	}
	first := token[0]
	if first < 'A' || first > 'Z' {
		return false
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		switch c {
		case ':', '/', '-', '.', '[', ']', ',', '|':
			continue
		}
		return false
	}
	return true
}

// skipSpaces advances over ASCII spaces.
func skipSpaces(s string, i int) int {
	for i < len(s) && s[i] == ' ' {
		i++
	}
	return i
}
