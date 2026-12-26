package john

import (
	"regexp"
	"strings"

	"spell/internal/spellbook"
)

// parsedHelp is the structured form of the captured john help and man page.
type parsedHelp struct {
	synopsis string
	usage    []string
	args     []spellbook.Arg
	flags    []spellbook.Flag
}

var (
	// usageLineRe matches the documented john usage line.
	usageLineRe = regexp.MustCompile(`^Usage:\s*(.+)$`)
	// usageOptionLineRe matches a no-argument usage option line such as
	// "--wordlist=FILE --stdin    wordlist mode, read words from FILE or stdin".
	usageOptionLineRe = regexp.MustCompile(`^(--\S.*?)\s{2,}(\S.*)$`)
	// manOptionLineRe matches a man page option header line such as
	// "       -external:MODE" or "       -show  Shows ...".
	manOptionLineRe = regexp.MustCompile(`^ {7}-([A-Za-z0-9][A-Za-z0-9-]*)(.*)$`)
)

// manNameMap maps older man page option names to the canonical names shown
// by the john 1.9.0 usage output.
var manNameMap = map[string]string{
	"makechars": "make-charset",
	"savemem":   "save-memory",
}

// parseHelp extracts the usage line, positional arguments, no-argument usage
// options, and man page options from sanitized john help text.
func parseHelp(text string) parsedHelp {
	var parsed parsedHelp
	parsed.flags = parseUsageOptions(text)
	manFlags := parseManOptions(text)
	byName := make(map[string]bool, len(parsed.flags))
	for _, flag := range parsed.flags {
		byName[flag.Name] = true
	}
	// The binary usage output is authoritative for option names and
	// descriptions. The man page fills in any option the usage output omits.
	for _, man := range manFlags {
		if byName[man.Name] {
			continue
		}
		parsed.flags = append(parsed.flags, man)
		byName[man.Name] = true
	}
	parsed.synopsis, parsed.usage = parseUsageLine(text)
	parsed.args = usageArgs(parsed.usage)
	return parsed
}

// parseUsageLine extracts the first Usage line from the captured text.
func parseUsageLine(text string) (string, []string) {
	var usage []string
	synopsis := ""
	for _, raw := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(raw)
		if m := usageLineRe.FindStringSubmatch(trimmed); m != nil {
			line := strings.TrimSpace(m[1])
			if line != "" {
				if synopsis == "" {
					synopsis = line
				}
				usage = append(usage, line)
			}
			break
		}
	}
	return synopsis, usage
}

// parseUsageOptions parses the option summary printed by john with no
// arguments, stopping at the man page NAME section.
func parseUsageOptions(text string) []spellbook.Flag {
	var flags []spellbook.Flag
	seen := make(map[string]bool)
	lastFlag := -1
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, " ")
		trimmed := strings.TrimSpace(line)
		if trimmed == "NAME" && !strings.HasPrefix(line, " ") {
			break
		}
		if strings.HasPrefix(line, "--") {
			m := usageOptionLineRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			spec := m[1]
			description := strings.TrimSpace(m[2])
			added := false
			for _, token := range strings.Fields(spec) {
				if !strings.HasPrefix(token, "--") {
					continue
				}
				name, typ := parseUsageToken(strings.TrimPrefix(token, "--"))
				if name == "" || seen[name] {
					continue
				}
				seen[name] = true
				flags = append(flags, spellbook.Flag{
					Name:        name,
					Type:        typ,
					Description: description,
				})
				added = true
			}
			if added {
				lastFlag = len(flags) - 1
			}
			continue
		}
		if lastFlag >= 0 && len(line) > 0 && (line[0] == ' ' || line[0] == '\t') && trimmed != "" {
			flags[lastFlag].Description = joinText(flags[lastFlag].Description, trimmed)
		}
	}
	return flags
}

// parseUsageToken splits one usage option token into its name and value
// placeholder. The placeholder may be attached with "=" or shown in optional
// brackets such as "--incremental[=MODE]".
func parseUsageToken(token string) (name, typ string) {
	eq := strings.Index(token, "=")
	br := strings.Index(token, "[")
	switch {
	case br >= 0 && (eq < 0 || br < eq):
		// Optional bracketed value such as "--incremental[=MODE]".
		name = strings.TrimSpace(token[:br])
		rest := token[br:]
		if end := strings.Index(rest, "]"); end >= 0 {
			rest = rest[1:end]
		}
		rest = strings.TrimLeft(rest, "=:")
		typ = strings.TrimSpace(rest)
	case eq >= 0:
		name = strings.TrimSpace(token[:eq])
		typ = strings.TrimSpace(token[eq+1:])
	default:
		name = strings.TrimSpace(token)
	}
	if typ == "" {
		typ = "bool"
	}
	return name, typ
}

// parseManOptions parses the OPTIONS section of man john. It supports both
// options whose description starts on the next indented line and options
// whose description is inline after the option token.
func parseManOptions(text string) []spellbook.Flag {
	var flags []spellbook.Flag
	inOptions := false
	var current *spellbook.Flag
	flush := func() {
		if current == nil {
			return
		}
		current.Description = collapseSpaces(current.Description)
		if current.Type == "" {
			current.Type = "bool"
		}
		if current.Name != "" {
			flags = append(flags, *current)
		}
		current = nil
	}
	for _, raw := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(raw)
		if !inOptions {
			if trimmed == "OPTIONS" && raw == "OPTIONS" {
				inOptions = true
			}
			continue
		}
		if raw == "MODES" || raw == "FILES" || raw == "SEE ALSO" || raw == "AUTHOR" {
			flush()
			break
		}
		if m := manOptionLineRe.FindStringSubmatch(strings.TrimRight(raw, " ")); m != nil {
			flush()
			name := m[1]
			if canonical, ok := manNameMap[name]; ok {
				name = canonical
			}
			typ, description := parseManHeaderRest(m[2])
			current = &spellbook.Flag{
				Name:        name,
				Type:        typ,
				Description: description,
			}
			continue
		}
		if current != nil && trimmed != "" {
			current.Description = appendManLine(current.Description, trimmed)
		}
	}
	flush()
	return flags
}

// parseManHeaderRest splits the remainder of a man page option header into an
// optional value placeholder and an inline description.
func parseManHeaderRest(rest string) (typ, description string) {
	if rest == "" {
		return "", ""
	}
	if strings.HasPrefix(rest, ":") {
		body := rest[1:]
		if idx := strings.IndexAny(body, " \t"); idx >= 0 {
			return strings.TrimSpace(body[:idx]), strings.TrimSpace(body[idx:])
		}
		return strings.TrimSpace(body), ""
	}
	if strings.HasPrefix(rest, "[") {
		if end := strings.Index(rest, "]"); end >= 0 {
			inner := strings.TrimLeft(rest[1:end], ":=")
			return strings.TrimSpace(inner), strings.TrimSpace(rest[end+1:])
		}
	}
	return "", strings.TrimSpace(rest)
}

// appendManLine joins a wrapped man page description line, undoing end-of-line
// hyphenation when a hyphenated word was split across lines.
func appendManLine(existing, line string) string {
	line = strings.TrimSpace(line)
	existing = strings.TrimSpace(existing)
	if existing == "" {
		return line
	}
	if strings.HasSuffix(existing, "-") && line != "" && line[0] >= 'a' && line[0] <= 'z' {
		return strings.TrimSuffix(existing, "-") + line
	}
	return existing + " " + line
}

// usageArgs extracts positional arguments from john usage lines. The
// documented argument is the optional variadic password-files list.
func usageArgs(usage []string) []spellbook.Arg {
	var args []spellbook.Arg
	seen := make(map[string]bool)
	for _, line := range usage {
		for _, token := range strings.Fields(line) {
			if token == "john" || token == "[OPTIONS]" || token == "[options]" || strings.HasPrefix(token, "-") {
				continue
			}
			variadic := strings.HasSuffix(token, "...")
			body := strings.TrimSuffix(token, "...")
			optional := false
			if strings.HasPrefix(body, "[") && strings.HasSuffix(body, "]") {
				optional = true
				body = body[1 : len(body)-1]
			}
			name := strings.ToLower(strings.TrimSpace(body))
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			args = append(args, spellbook.Arg{
				Name:        name,
				Description: "Password files to check",
				Required:    !optional,
				Variadic:    variadic || name == "password-files",
			})
		}
	}
	return args
}

// joinText appends a continuation fragment with a single space.
func joinText(a, b string) string {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " " + b
}

// collapseSpaces trims and collapses all whitespace runs to single spaces.
func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
