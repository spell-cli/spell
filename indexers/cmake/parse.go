package cmake

import (
	"regexp"
	"strings"

	"spell/internal/spellbook"
)

// doc is the parsed form of the captured cmake help output.
type doc struct {
	synopsis    string
	usage       []string
	description string
	flags       []spellbook.Flag
}

// optionDelimiter matches the spaced equals sign that separates an option
// spelling from its description in cmake --help. Embedded equals signs such as
// -Werror=dev and --log-level=<level> are followed by non-space characters.
var optionDelimiter = regexp.MustCompile(`[ \t\n]+=[ \t\n]+|=[ \t\n]+`)

// parseHelp parses the sanitized cmake version and help text.
func parseHelp(text string) doc {
	var d doc
	lines := strings.Split(text, "\n")

	// Usage section.
	usageStart := findLine(lines, "Usage")
	if usageStart >= 0 {
		for i := usageStart + 1; i < len(lines); i++ {
			line := lines[i]
			if strings.TrimSpace(line) == "" {
				if len(d.usage) > 0 {
					usageStart = i
					break
				}
				continue
			}
			if line[0] != ' ' && line[0] != '\t' {
				usageStart = i - 1
				break
			}
			d.usage = append(d.usage, collapseSpaces(line))
			usageStart = i
		}
		if len(d.usage) > 0 {
			d.synopsis = d.usage[0]
		}
	}

	// Description paragraph between the usage block and Options.
	optionsStart := findLine(lines, "Options")
	if optionsStart >= 0 && usageStart >= 0 && usageStart < optionsStart {
		var desc []string
		for i := usageStart + 1; i < optionsStart; i++ {
			if trimmed := strings.TrimSpace(lines[i]); trimmed != "" {
				desc = append(desc, trimmed)
			}
		}
		d.description = collapseSpaces(strings.Join(desc, " "))
	}

	// Options section.
	if optionsStart >= 0 {
		var block []string
		flush := func() {
			if len(block) == 0 {
				return
			}
			if flag, ok := parseOptionBlock(block); ok {
				d.flags = append(d.flags, flag)
			}
			block = nil
		}
		for i := optionsStart + 1; i < len(lines); i++ {
			line := lines[i]
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				flush()
				continue
			}
			// Section headings such as Generators are not indented.
			if line[0] != ' ' && line[0] != '\t' {
				flush()
				break
			}
			if strings.HasPrefix(line, "  -") {
				flush()
				block = append(block, line)
				continue
			}
			if len(block) > 0 {
				block = append(block, line)
			}
		}
		flush()
	}

	d.flags = dedupeFlags(d.flags)
	return d
}

// findLine returns the index of the first line whose trimmed text equals want.
func findLine(lines []string, want string) int {
	for i, line := range lines {
		if strings.TrimSpace(line) == want {
			return i
		}
	}
	return -1
}

// parseOptionBlock turns one option block into a single flag. Each block has
// one or more comma-separated spellings followed by an equals sign and a
// description that may wrap onto following lines.
func parseOptionBlock(block []string) (spellbook.Flag, bool) {
	raw := strings.Join(block, "\n")
	loc := optionDelimiter.FindStringIndex(raw)
	if loc == nil {
		return spellbook.Flag{}, false
	}
	spec := strings.TrimSpace(raw[:loc[0]])
	desc := collapseSpaces(raw[loc[1]:])
	spec = collapseSpaces(spec)
	if spec == "" || desc == "" {
		return spellbook.Flag{}, false
	}
	parts := strings.Split(spec, ",")
	var names []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || strings.HasPrefix(part, "/") {
			continue
		}
		names = append(names, part)
	}
	if len(names) == 0 {
		return spellbook.Flag{}, false
	}

	// Prefer a double-dash spelling as canonical, otherwise the first spelling.
	chosen := names[0]
	doubleDash := false
	for _, name := range names {
		if strings.HasPrefix(name, "--") {
			chosen = name
			doubleDash = true
			break
		}
	}
	flag, ok := parseOptionSpelling(chosen, doubleDash)
	if !ok {
		return spellbook.Flag{}, false
	}
	if doubleDash && len([]rune(chosen)) > 2 {
		flag.Short = shortAlias(names, chosen)
	}
	flag.Description = truncateText(desc, maxExplanation)
	flag.Type = placeholderType(flag.Type)
	return flag, true
}

// parseOptionSpelling parses one option spelling such as "-S <path>" or
// "--preset=<preset>". The returned Type is the raw placeholder text.
func parseOptionSpelling(spelling string, doubleDash bool) (spellbook.Flag, bool) {
	if !strings.HasPrefix(spelling, "-") {
		return spellbook.Flag{}, false
	}
	body := spelling
	if doubleDash {
		body = strings.TrimPrefix(body, "--")
	} else {
		body = strings.TrimPrefix(body, "-")
	}
	if body == "" {
		return spellbook.Flag{}, false
	}
	nameEnd := len(body)
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c == ' ' || c == '\t' || c == '[' {
			nameEnd = i
			break
		}
		if c == '=' && i+1 < len(body) && (body[i+1] == '<' || body[i+1] == '[') {
			nameEnd = i
			break
		}
	}
	name := body[:nameEnd]
	if name == "" {
		return spellbook.Flag{}, false
	}
	rest := strings.TrimSpace(body[nameEnd:])
	if strings.HasPrefix(rest, "=") {
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "="))
	}
	flag := spellbook.Flag{Name: name, SingleDash: !doubleDash}
	if rest != "" {
		flag.Type = rest
	} else {
		flag.Type = "bool"
	}
	return flag, true
}

// shortAlias finds a one-letter short spelling among the comma separated
// aliases of a double-dash option.
func shortAlias(names []string, canonical string) string {
	for _, name := range names {
		if name == canonical {
			continue
		}
		if !strings.HasPrefix(name, "-") || strings.HasPrefix(name, "--") {
			continue
		}
		candidate := strings.TrimPrefix(name, "-")
		if len([]rune(candidate)) == 1 {
			return candidate
		}
	}
	return ""
}

// placeholderType normalizes a raw cmake placeholder into a compact flag type.
func placeholderType(raw string) string {
	raw = collapseSpaces(raw)
	if raw == "" {
		return "bool"
	}
	if strings.HasPrefix(raw, "<") {
		end := strings.Index(raw, ">")
		if end > 0 {
			core := raw[1:end]
			after := raw[end+1:]
			if after != "" && !strings.HasPrefix(after, " ") {
				core += after
			}
			core = strings.ReplaceAll(core, "<", "")
			core = strings.ReplaceAll(core, ">", "")
			return strings.TrimSpace(core)
		}
	}
	if strings.HasPrefix(raw, "[") {
		inner := strings.TrimSpace(strings.Trim(raw, "[]"))
		inner = strings.TrimPrefix(inner, "=")
		inner = strings.TrimSpace(inner)
		if strings.HasPrefix(inner, "<") && strings.HasSuffix(inner, ">") {
			inner = strings.TrimSpace(inner[1 : len(inner)-1])
		}
		if strings.Contains(inner, "][") {
			inner = strings.ReplaceAll(inner, "][", "|")
		}
		inner = strings.ReplaceAll(inner, "<", "")
		inner = strings.ReplaceAll(inner, ">", "")
		if inner != "" {
			return inner
		}
		return "bool"
	}
	if fields := strings.Fields(raw); len(fields) > 0 {
		return fields[0]
	}
	return "bool"
}

// dedupeFlags drops repeated flag names, keeping the first occurrence.
func dedupeFlags(flags []spellbook.Flag) []spellbook.Flag {
	seen := make(map[string]bool, len(flags))
	out := make([]spellbook.Flag, 0, len(flags))
	for _, f := range flags {
		if seen[f.Name] {
			continue
		}
		seen[f.Name] = true
		out = append(out, f)
	}
	return out
}

// usageArgs extracts positional arguments from cmake usage lines. Options and
// the placeholders that belong to option arguments are skipped.
func usageArgs(usage []string, flags []spellbook.Flag) []spellbook.Arg {
	takesValue := make(map[string]bool)
	for _, f := range flags {
		if f.Type != "" && f.Type != "bool" && f.SingleDash {
			takesValue[f.Name] = true
		}
	}
	var args []spellbook.Arg
	seen := make(map[string]bool)
	for _, line := range usage {
		tokens := strings.Fields(line)
		if len(tokens) == 0 {
			continue
		}
		start := 0
		if tokens[0] == toolName {
			start = 1
		}
		for i := start; i < len(tokens); i++ {
			token := tokens[i]
			if strings.HasPrefix(token, "-") {
				name := strings.TrimLeft(token, "-")
				if takesValue[name] {
					i++
				}
				continue
			}
			if token == "[options]" || token == "[OPTIONS]" {
				continue
			}
			name := strings.Trim(token, "<>[]")
			name = strings.TrimSuffix(name, "...")
			if name == "" || seen[name] || strings.HasPrefix(name, "-") {
				continue
			}
			seen[name] = true
			args = append(args, spellbook.Arg{
				Name:     name,
				Type:     "path",
				Required: strings.HasPrefix(token, "<"),
				Variadic: strings.HasSuffix(name, "..."),
			})
		}
	}
	return args
}

// collapseSpaces trims and collapses all whitespace runs to single spaces.
func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// truncateText shortens s to at most max runes and marks the cut.
func truncateText(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return strings.TrimSpace(string(runes[:max])) + "..."
}
