package svn

import (
	"regexp"
	"strings"

	"spell/internal/helpadapter"
	"spell/internal/spellbook"
)

// parsedHelp is the structured form of one captured svn help page.
type parsedHelp struct {
	Summary     string
	Aliases     []string
	Usage       []string
	Synopsis    string
	Flags       []spellbook.Flag
	Explanation string
}

// usageArgs extracts positional arguments from documented usage lines.
var (
	enumerationRe    = regexp.MustCompile(`^\d+\.\s+`)
	revisionSuffixRe = regexp.MustCompile(`\[@[A-Z0-9]+\]`)
	argNameRe        = regexp.MustCompile(`^[A-Z][A-Z0-9_-]*$`)
)

// flagValueNext lists option tokens that consume the following token as their
// value when they appear outside a bracketed usage group.
var flagValueNext = map[string]bool{
	"-F": true, "-c": true, "-l": true, "-m": true, "-r": true, "-x": true,
	"--accept": true, "--change": true, "--changelist": true, "--depth": true,
	"--diff-cmd": true, "--editor-cmd": true, "--encoding": true, "--extensions": true,
	"--file": true, "--limit": true, "--message": true, "--native-eol": true,
	"--new": true, "--old": true, "--revision": true, "--search": true,
	"--search-and": true, "--set-depth": true, "--show-item": true, "--show-revs": true,
	"--strip": true, "--targets": true, "--with-revprop": true,
}

// parseSubcommandHelp parses one sanitized "svn help <command>" page. The
// command name is passed separately because the page header repeats it with
// optional aliases before the summary.
func parseSubcommandHelp(cmd, text string) parsedHelp {
	lines := strings.Split(text, "\n")
	var p parsedHelp
	usageStart := -1
	for i, line := range lines {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "usage:") {
			usageStart = i
			break
		}
	}
	if usageStart < 0 {
		p.Summary = summarizeHeader(cmd, lines, &p.Aliases)
		p.Explanation = summarizeHeader(cmd, lines, nil)
		return p
	}

	p.Summary = summarizeHeader(cmd, lines[:usageStart], &p.Aliases)
	p.Usage = collectUsage(lines, usageStart, cmd)
	if len(p.Usage) > 0 {
		p.Synopsis = p.Usage[0]
	}

	// Collect the prose paragraphs between the usage block and the options
	// block as the plain-language explanation.
	next := usageEndIndex(lines, usageStart)
	var prose []string
	for i := next; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "Valid options:" || strings.HasPrefix(trimmed, "(Use '-v'") {
			break
		}
		if trimmed == "" {
			continue
		}
		prose = append(prose, trimmed)
	}
	p.Explanation = truncateText(collapseSpaces(strings.Join(prose, " ")), maxExplanation)
	p.Flags = parseOptions(lines)
	return p
}

// parseRootHelp extracts the root usage and description from "svn help".
func parseRootHelp(text string) parsedHelp {
	lines := strings.Split(text, "\n")
	var p parsedHelp
	var desc []string
	skippingCommands := false
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(strings.ToLower(trimmed), "usage:") {
			if u := collapseSpaces(strings.TrimSpace(trimmed[len("usage:"):])); u != "" {
				p.Usage = appendUnique(p.Usage, u)
				if p.Synopsis == "" {
					p.Synopsis = u
				}
			}
			continue
		}
		if trimmed == "Available subcommands:" {
			skippingCommands = true
			continue
		}
		if skippingCommands {
			if trimmed == "" {
				skippingCommands = false
				continue
			}
			if isSubcommandListing(raw) {
				continue
			}
			skippingCommands = false
		}
		if trimmed == "" {
			continue
		}
		desc = append(desc, trimmed)
	}
	p.Explanation = truncateText(collapseSpaces(strings.Join(desc, " ")), maxExplanation)
	return p
}

// isSubcommandListing reports whether a line in the root command list holds
// only a command name with optional aliases.
func isSubcommandListing(raw string) bool {
	return strings.HasPrefix(raw, "   ")
}

// summarizeHeader extracts a summary and optional command aliases from the
// header lines that precede "usage:". Headers look like "cmd (a, b): summary"
// or "cmd: summary" and may wrap onto continuation lines.
func summarizeHeader(cmd string, lines []string, aliases *[]string) string {
	var parts []string
	for _, raw := range lines {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	header := collapseSpaces(strings.Join(parts, " "))
	if idx := strings.IndexByte(header, ':'); idx >= 0 {
		head := strings.TrimSpace(header[:idx])
		if aliases != nil {
			if open := strings.IndexByte(head, '('); open >= 0 {
				if close := strings.LastIndexByte(head, ')'); close > open {
					for _, a := range strings.Split(head[open+1:close], ",") {
						if a = strings.TrimSpace(a); a != "" {
							*aliases = append(*aliases, a)
						}
					}
				}
			}
		}
		header = strings.TrimSpace(header[idx+1:])
	}
	if header == "" {
		return helpadapter.HumanizePath([]string{cmd}, toolName)
	}
	return header
}

// collectUsage returns the documented usage alternatives with wrapping
// resolved, enumeration removed, and annotation lines dropped.
func collectUsage(lines []string, start int, cmd string) []string {
	var usage []string
	first := stripUsagePrefix(lines[start])
	current := stripEnumeration(collapseSpaces(first))
	flush := func() {
		if current != "" {
			usage = appendUnique(usage, current)
		}
		current = ""
	}
	for i := start + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" {
			break
		}
		if strings.HasPrefix(trimmed, "(") {
			// A descriptive annotation such as "(the 'complete' merge)".
			continue
		}
		if enumerationRe.MatchString(trimmed) {
			flush()
			current = stripEnumeration(collapseSpaces(trimmed))
			continue
		}
		if strings.HasSuffix(current, "\\") {
			current = strings.TrimSpace(strings.TrimSuffix(current, "\\")) + " " + trimmed
			current = collapseSpaces(current)
			continue
		}
		if startsWithCommand(trimmed, cmd) {
			flush()
			current = collapseSpaces(trimmed)
			continue
		}
		flush()
		current = collapseSpaces(trimmed)
	}
	flush()
	return usage
}

// usageEndIndex returns the index of the first blank line after the usage
// block, or len(lines) when the block runs to the end.
func usageEndIndex(lines []string, start int) int {
	for i := start + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			return i + 1
		}
	}
	return len(lines)
}

// stripUsagePrefix removes a leading "usage:" in any case.
func stripUsagePrefix(line string) string {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < len("usage:") {
		return trimmed
	}
	return strings.TrimSpace(trimmed[len("usage:"):])
}

// stripEnumeration removes a leading usage alternative number such as "1. ".
func stripEnumeration(s string) string {
	return strings.TrimSpace(enumerationRe.ReplaceAllString(s, ""))
}

// startsWithCommand reports whether a usage line begins with the command name
// followed by whitespace.
func startsWithCommand(line, cmd string) bool {
	if cmd == "" {
		return false
	}
	if !strings.HasPrefix(line, cmd) {
		return false
	}
	return len(line) == len(cmd) || line[len(cmd)] == ' '
}

// parseOptions extracts the "Valid options:" block from one help page.
func parseOptions(lines []string) []spellbook.Flag {
	var flags []spellbook.Flag
	seen := make(map[string]bool)
	inOptions := false
	last := -1
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "Valid options:" {
			inOptions = true
			last = -1
			continue
		}
		if !inOptions {
			continue
		}
		if strings.HasPrefix(trimmed, "(Use '-v'") {
			break
		}
		if trimmed == "" {
			last = -1
			continue
		}
		if strings.HasPrefix(raw, "  -") && !strings.HasPrefix(raw, "   ") {
			spec, desc, ok := strings.Cut(trimmed, " : ")
			if !ok {
				last = -1
				continue
			}
			flag, ok := parseFlagSpec(spec)
			if !ok || seen[flag.Name] {
				last = -1
				continue
			}
			flag.Description = collapseSpaces(desc)
			seen[flag.Name] = true
			flags = append(flags, flag)
			last = len(flags) - 1
			continue
		}
		if last >= 0 {
			flags[last].Description = joinSpaces(flags[last].Description, trimmed)
		}
	}
	return flags
}

// parseFlagSpec parses an svn option specification such as
// "--depth ARG", "-N [--non-recursive]", or "-r [--revision] ARG".
func parseFlagSpec(spec string) (spellbook.Flag, bool) {
	var f spellbook.Flag
	var placeholder string
	for _, tok := range strings.Fields(spec) {
		switch {
		case strings.HasPrefix(tok, "[--") && strings.HasSuffix(tok, "]"):
			if f.Name == "" {
				f.Name = strings.TrimSuffix(strings.TrimPrefix(tok, "[--"), "]")
			}
		case strings.HasPrefix(tok, "--"):
			name := strings.TrimPrefix(tok, "--")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				if placeholder == "" {
					placeholder = name[eq+1:]
				}
				name = name[:eq]
			}
			if name != "" {
				f.Name = name
			}
		case strings.HasPrefix(tok, "-") && len(tok) >= 2:
			if len([]rune(tok[1:])) == 1 {
				f.Short = tok[1:]
			} else {
				f.Short = tok[1:2]
				if placeholder == "" {
					placeholder = tok[2:]
				}
			}
		case strings.HasPrefix(tok, "["):
			continue
		default:
			if placeholder == "" {
				placeholder = tok
			}
		}
	}
	if f.Name == "" {
		if f.Short == "" {
			return spellbook.Flag{}, false
		}
		f.Name = f.Short
	}
	if !validFlagName(f.Name) {
		return spellbook.Flag{}, false
	}
	if placeholder == "" {
		f.Type = "bool"
	} else {
		f.Type = flagType(f.Name, placeholder)
	}
	return f, true
}

// validFlagName reports whether a parsed option name is usable.
func validFlagName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}

// flagType maps a documented svn placeholder to a normalized flag type.
func flagType(name, placeholder string) string {
	switch name {
	case "limit", "strip":
		return "int"
	}
	return "string"
}

// svnArgs extracts positional arguments from documented usage lines. It
// removes option groups, skips option tokens and their values, then retains
// uppercase argument placeholders with optionality and variadic markers.
func svnArgs(usage []string, cmd string) []spellbook.Arg {
	var args []spellbook.Arg
	index := make(map[string]int)
	for _, rawUsage := range usage {
		line := stripCommandPrefix(rawUsage, cmd)
		line = removeOptionGroups(line)
		line = stripParenthetical(line)
		line = strings.ReplaceAll(line, " ...", "...")
		skipNext := false
		for _, tok := range strings.Fields(line) {
			if skipNext {
				skipNext = false
				continue
			}
			if tok == "|" || tok == "\\" {
				continue
			}
			if strings.HasPrefix(tok, "-") {
				name := tok
				if eq := strings.IndexByte(name, '='); eq >= 0 {
					name = name[:eq]
				}
				if flagValueNext[name] && !strings.Contains(tok, "=") {
					skipNext = true
				}
				continue
			}
			tok = revisionSuffixRe.ReplaceAllString(tok, "")
			optional := false
			if strings.HasPrefix(tok, "[") && strings.HasSuffix(tok, "]") {
				optional = true
				tok = tok[1 : len(tok)-1]
			}
			tok = strings.Trim(tok, "[]")
			variadic := false
			for strings.HasSuffix(tok, "...") {
				variadic = true
				tok = strings.TrimSuffix(tok, "...")
			}
			tok = strings.TrimSpace(tok)
			if !argNameRe.MatchString(tok) {
				continue
			}
			if idx, ok := index[tok]; ok {
				if !optional {
					args[idx].Required = true
				}
				if variadic {
					args[idx].Variadic = true
				}
				continue
			}
			index[tok] = len(args)
			args = append(args, spellbook.Arg{Name: tok, Required: !optional, Variadic: variadic})
		}
	}
	return args
}

// stripCommandPrefix removes an optional leading "svn" and command token from
// a usage line so only positional placeholders remain.
func stripCommandPrefix(line, cmd string) string {
	fields := strings.Fields(line)
	if len(fields) > 0 && fields[0] == toolID {
		fields = fields[1:]
	}
	if cmd != "" && len(fields) > 0 && strings.EqualFold(fields[0], cmd) {
		fields = fields[1:]
	}
	return strings.Join(fields, " ")
}

// removeOptionGroups drops balanced bracket groups that contain option syntax
// (a dash) while keeping positional optional groups such as "[PATH...]".
func removeOptionGroups(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '[' {
			b.WriteByte(s[i])
			continue
		}
		end := matchingBracket(s, i, '[', ']')
		if end < 0 {
			b.WriteByte(s[i])
			continue
		}
		group := s[i : end+1]
		inner := s[i+1 : end]
		if strings.ContainsAny(inner, "-") {
			i = end
			continue
		}
		b.WriteString(group)
		i = end
	}
	return b.String()
}

// stripParenthetical removes balanced parenthetical text from a usage line.
func stripParenthetical(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '(' {
			b.WriteByte(s[i])
			continue
		}
		end := matchingBracket(s, i, '(', ')')
		if end < 0 {
			b.WriteByte(s[i])
			continue
		}
		i = end
	}
	return b.String()
}

// matchingBracket returns the index of the closing delimiter matching the
// opening delimiter at start, or -1 when unbalanced.
func matchingBracket(s string, start int, open, close byte) int {
	depth := 0
	for i := start; i < len(s); i++ {
		switch s[i] {
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// appendUnique appends value when it is not already present in values.
func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// collapseSpaces trims and collapses all whitespace runs to single spaces.
func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// joinSpaces joins two fragments into normalized single-space text.
func joinSpaces(a, b string) string {
	a = collapseSpaces(a)
	b = collapseSpaces(b)
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " " + b
}

// truncateText cuts s to at most limit runes at a word boundary.
func truncateText(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	cut := runes[:limit]
	for i := len(cut) - 1; i > limit/2; i-- {
		if cut[i] == ' ' {
			cut = cut[:i]
			break
		}
	}
	return strings.TrimSpace(string(cut)) + "..."
}
