package hashcat

import (
	"regexp"
	"strings"

	"spell/internal/spellbook"
)

// modeEntry is one row from an attack mode or hash mode table.
type modeEntry struct {
	ID       string
	Name     string
	Category string
}

// parsedHelp is the structured form of the captured hashcat --help output.
type parsedHelp struct {
	synopsis    string
	usage       []string
	args        []spellbook.Arg
	flags       []spellbook.Flag
	attackModes []modeEntry
	hashModes   []modeEntry
}

var (
	// usageLineRe matches the documented hashcat usage line.
	usageLineRe = regexp.MustCompile(`^Usage:\s*(.+)$`)
	// sectionRe matches bracketed section headings such as "- [ Options ] -".
	sectionRe = regexp.MustCompile(`^- \[ (.+) \] -$`)
)

// parseHelp extracts usage, options, positional arguments, attack modes, and
// hash modes from sanitized hashcat help text.
func parseHelp(text string) parsedHelp {
	var parsed parsedHelp
	lines := strings.Split(text, "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || !strings.HasPrefix(line, "Usage:") {
			continue
		}
		if m := usageLineRe.FindStringSubmatch(line); m != nil {
			synopsis := strings.TrimSpace(m[1])
			if synopsis != "" {
				if parsed.synopsis == "" {
					parsed.synopsis = synopsis
				}
				parsed.usage = append(parsed.usage, synopsis)
			}
		}
	}
	parsed.args = usageArgs(parsed.usage)

	section := ""
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if m := sectionRe.FindStringSubmatch(trimmed); m != nil {
			section = strings.TrimSpace(m[1])
			continue
		}
		switch section {
		case "Options":
			if flag, ok := parseOptionRow(raw); ok {
				parsed.flags = append(parsed.flags, flag)
			}
		case "Attack Modes":
			if row, ok := parseTableRow(trimmed); ok {
				parsed.attackModes = append(parsed.attackModes, modeEntry{ID: row.ID, Name: row.Name})
			}
		case "Hash modes":
			if row, ok := parseTableRow(trimmed); ok {
				parsed.hashModes = append(parsed.hashModes, modeEntry{ID: row.ID, Name: row.Name, Category: row.Category})
			}
		}
	}
	parsed.flags = dedupeFlags(parsed.flags)
	return parsed
}

// parseOptionRow parses one option table row:
//
//	-m, --hash-type | Num | Hash-type, references below ... | -m 1000
//
// The fourth example column is intentionally dropped; the option example is
// not a separate documented flag.
func parseOptionRow(raw string) (spellbook.Flag, bool) {
	parts := strings.Split(raw, "|")
	if len(parts) < 4 {
		return spellbook.Flag{}, false
	}
	spec := strings.TrimSpace(parts[0])
	if !strings.Contains(spec, "--") {
		return spellbook.Flag{}, false
	}
	flag := spellbook.Flag{
		Type:        strings.TrimSpace(parts[1]),
		Description: strings.TrimSpace(parts[2]),
	}
	if flag.Type == "" {
		flag.Type = "bool"
	}
	for _, token := range strings.Split(spec, ",") {
		token = strings.TrimSpace(token)
		switch {
		case strings.HasPrefix(token, "--"):
			flag.Name = strings.TrimSpace(strings.TrimPrefix(token, "--"))
		case strings.HasPrefix(token, "-"):
			short := strings.TrimSpace(strings.TrimPrefix(token, "-"))
			if len([]rune(short)) == 1 {
				flag.Short = short
			}
		}
	}
	if flag.Name == "" || flag.Description == "" {
		return spellbook.Flag{}, false
	}
	return flag, true
}

// parseTableRow parses a pipe-separated mode table row. Rows without a
// numeric identifier, such as headers and separators, are ignored.
func parseTableRow(line string) (modeEntry, bool) {
	parts := strings.Split(line, "|")
	if len(parts) < 2 {
		return modeEntry{}, false
	}
	id := strings.TrimSpace(parts[0])
	if !isDigits(id) {
		return modeEntry{}, false
	}
	name := strings.TrimSpace(parts[1])
	if name == "" {
		return modeEntry{}, false
	}
	category := ""
	if len(parts) > 2 {
		category = strings.TrimSpace(parts[2])
	}
	return modeEntry{ID: id, Name: name, Category: category}, true
}

// isDigits reports whether s is a non-empty run of ASCII digits.
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// dedupeFlags drops repeated flag names, keeping the first occurrence.
func dedupeFlags(flags []spellbook.Flag) []spellbook.Flag {
	seen := make(map[string]bool, len(flags))
	out := make([]spellbook.Flag, 0, len(flags))
	for _, flag := range flags {
		if flag.Name == "" || seen[flag.Name] {
			continue
		}
		seen[flag.Name] = true
		out = append(out, flag)
	}
	return out
}

// usageArgs extracts the positional arguments documented by hashcat's usage
// line: a required hash/hashfile/hccapxfile and an optional variadic
// dictionary/mask/directory input.
func usageArgs(usage []string) []spellbook.Arg {
	if len(usage) == 0 {
		return nil
	}
	fields := strings.Fields(usage[0])
	var args []spellbook.Arg
	for _, token := range fields {
		if token == "hashcat" || token == "[options]..." || token == "[options]" {
			continue
		}
		if strings.HasPrefix(token, "[") && strings.HasSuffix(token, "]...") {
			body := strings.TrimSuffix(strings.TrimPrefix(token, "["), "]...")
			args = append(args, spellbook.Arg{
				Name:        strings.Split(body, "|")[0],
				Type:        body,
				Description: "Dictionary, mask, or directory input depending on the attack mode",
				Variadic:    true,
			})
			continue
		}
		args = append(args, spellbook.Arg{
			Name:        strings.Split(token, "|")[0],
			Type:        token,
			Description: "Hash, hash file, or hccapx file to crack",
			Required:    true,
		})
	}
	return args
}
