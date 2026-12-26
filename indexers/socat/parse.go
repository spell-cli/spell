package socat

import (
	"strings"

	"spell/internal/spellbook"
)

// maxExplanation caps the generated explanation length in runes.
const maxExplanation = 2000

// parsedUsage holds the logical synopsis lines extracted from the man page.
type parsedUsage struct {
	synopsis string
	usage    []string
}

// parseUsage extracts the socat command lines from the SYNOPSIS section of
// the man page, skipping the companion filan and procan entries.
func parseUsage(man string) parsedUsage {
	var out parsedUsage
	for _, raw := range strings.Split(manSection(man, "SYNOPSIS"), "\n") {
		trimmed := strings.Join(strings.Fields(raw), " ")
		if !strings.HasPrefix(trimmed, "socat ") {
			continue
		}
		if out.synopsis == "" {
			out.synopsis = trimmed
		}
		out.usage = append(out.usage, trimmed)
	}
	return out
}

// parseHelpUsage extracts the usage line from socat -h output as a fallback.
func parseHelpUsage(help string) string {
	lines := strings.Split(help, "\n")
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "Usage:") {
			if rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "Usage:")); rest != "" {
				return rest
			}
			for j := i + 1; j < len(lines); j++ {
				if next := strings.TrimSpace(lines[j]); next != "" {
					return next
				}
			}
			return ""
		}
		if strings.HasPrefix(trimmed, "socat [") {
			return trimmed
		}
	}
	return ""
}

// buildEntry converts the parsed fixtures into the single root entry.
func buildEntry(meta metaFile, helpText, man string, examples []spellbook.Example) spellbook.Entry {
	usage := parseUsage(man)
	if usage.synopsis == "" {
		if line := parseHelpUsage(helpText); line != "" {
			usage.synopsis = line
			usage.usage = []string{line}
		}
	}
	summary := strings.TrimSpace(meta.Summary)
	if summary == "" {
		summary = toolSummary
	}
	explanation := manProseBefore(manSection(man, "DESCRIPTION"), "Filan is a utility")
	if explanation == "" {
		explanation = summary
	}
	return spellbook.Entry{
		ID:          spellbook.NewID(toolID),
		Tool:        toolID,
		Summary:     summary,
		Intent:      rootIntent,
		Explanation: explanation,
		Synopsis:    usage.synopsis,
		Usage:       usage.usage,
		Args:        socatArgs(),
		Flags:       parseHelpFlags(helpText),
		Examples:    examples,
		SourceRef:   "fixture:socat",
	}
}

// socatArgs returns the two documented address arguments. Each address uses
// address-head[,opts] syntax rather than flags.
func socatArgs() []spellbook.Arg {
	return []spellbook.Arg{
		{
			Name:        "address",
			Type:        "address",
			Description: "First address, the left-hand data channel in <address-head>[,<opts>] syntax such as TCP4:host:port or - for STDIO.",
			Required:    true,
		},
		{
			Name:        "address2",
			Type:        "address",
			Description: "Second address, the right-hand data channel in <address-head>[,<opts>] syntax such as TCP4-LISTEN:port or OPEN:file.",
			Required:    true,
		},
	}
}

// leadingSpaces counts leading space and tab characters.
func leadingSpaces(line string) int {
	n := 0
	for i := 0; i < len(line); i++ {
		if line[i] == ' ' {
			n++
			continue
		}
		if line[i] == '\t' {
			n += 8 - n%8
			continue
		}
		break
	}
	return n
}

// manSection returns the lines under an all-caps man page heading, up to the
// next all-caps heading.
func manSection(man, heading string) string {
	lines := strings.Split(man, "\n")
	start := -1
	for i, line := range lines {
		if line == heading {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if isSectionHeading(lines[i]) {
			end = i
			break
		}
	}
	return strings.Join(lines[start+1:end], "\n")
}

// isSectionHeading reports whether line is an unindented all-caps man section
// heading such as EXAMPLES or SEE ALSO.
func isSectionHeading(line string) bool {
	if line == "" || line[0] == ' ' || line[0] == '\t' {
		return false
	}
	hasLetter := false
	for _, r := range line {
		switch {
		case r >= 'A' && r <= 'Z':
			hasLetter = true
		case r == ' ' || r == '-' || r == '/' || r == ',' || r == '.':
		default:
			return false
		}
	}
	return hasLetter
}

// manProseBefore returns the wrapped man section text up to the first line
// containing stop, collapsed into a single sanitized paragraph.
func manProseBefore(section, stop string) string {
	var parts []string
	for _, raw := range strings.Split(section, "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if stop != "" && strings.Contains(trimmed, stop) {
			break
		}
		parts = append(parts, trimmed)
	}
	return truncateText(joinWrapped(parts), maxExplanation)
}

// joinWrapped joins wrapped man lines with single spaces and repairs words
// hyphenated across a line break.
func joinWrapped(parts []string) string {
	out := ""
	for _, part := range parts {
		part = strings.Join(strings.Fields(part), " ")
		if part == "" {
			continue
		}
		if out == "" {
			out = part
			continue
		}
		if strings.HasSuffix(out, "-") && len(out) >= 2 && isLowerASCII(out[len(out)-2]) && isLowerASCII(part[0]) {
			out = out[:len(out)-1] + part
			continue
		}
		out += " " + part
	}
	return out
}

// isLowerASCII reports whether b is an ASCII lowercase letter.
func isLowerASCII(b byte) bool { return b >= 'a' && b <= 'z' }

// truncateText limits s to max runes, appending an ellipsis when cut.
func truncateText(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return strings.TrimSpace(string(runes[:max])) + "..."
}

// flagSpec is one expanded command line option parsed from socat -h syntax.
type flagSpec struct {
	name       string
	typ        string
	singleDash bool
	repeatable bool
}

// parseHelpFlags parses the general command line options listed in socat -h
// output. Address types and address options that follow the option list are
// argument syntax, not flags, and are intentionally skipped.
func parseHelpFlags(help string) []spellbook.Flag {
	inOptions := false
	seen := make(map[string]bool)
	var flags []spellbook.Flag
	add := func(flag spellbook.Flag) {
		if flag.Name == "" || seen[flag.Name] {
			return
		}
		seen[flag.Name] = true
		flags = append(flags, flag)
	}
	for _, raw := range strings.Split(help, "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "options (general command line options)") {
			inOptions = true
			continue
		}
		if !inOptions {
			continue
		}
		if strings.HasPrefix(trimmed, "bi-address:") {
			break
		}
		if !strings.HasPrefix(trimmed, "-") {
			continue
		}
		syntax, desc := splitHelpOption(trimmed)
		desc = strings.Join(strings.Fields(desc), " ")
		if desc == "" {
			continue
		}
		for _, spec := range expandOptionSyntax(syntax) {
			add(spellbook.Flag{
				Name:        spec.name,
				Type:        spec.typ,
				Description: desc,
				Repeatable:  spec.repeatable,
				SingleDash:  spec.singleDash,
			})
		}
	}
	return flags
}

// splitHelpOption splits one socat -h option line into its syntax token and
// description. Long options separate the name from the description with a
// single space; single dash options use a run of two or more spaces.
func splitHelpOption(trimmed string) (syntax, desc string) {
	if strings.HasPrefix(trimmed, "--") {
		if idx := strings.IndexAny(trimmed, " \t"); idx >= 0 {
			return trimmed[:idx], strings.TrimSpace(trimmed[idx:])
		}
		return trimmed, ""
	}
	if idx := indexDoubleSpace(trimmed); idx >= 0 {
		return strings.TrimSpace(trimmed[:idx]), strings.TrimSpace(trimmed[idx:])
	}
	if idx := strings.IndexAny(trimmed, " \t"); idx >= 0 {
		return strings.TrimSpace(trimmed[:idx]), strings.TrimSpace(trimmed[idx:])
	}
	return trimmed, ""
}

// expandOptionSyntax turns one documented option syntax token into concrete
// flag records, expanding shorthand such as -h|-? and -d0|1|2|3|4.
func expandOptionSyntax(syntax string) []flagSpec {
	syntax = strings.TrimSpace(syntax)
	if strings.HasPrefix(syntax, "--") {
		return []flagSpec{{name: syntax[2:], typ: "bool", singleDash: false}}
	}
	if !strings.HasPrefix(syntax, "-") {
		return nil
	}
	if strings.Contains(syntax, "|") {
		if syntax == "-h|-?" {
			return []flagSpec{
				{name: "h", typ: "bool", singleDash: true},
				{name: "?", typ: "bool", singleDash: true},
			}
		}
		if strings.HasPrefix(syntax, "-d0|") {
			var out []flagSpec
			for i, part := range strings.Split(syntax[1:], "|") {
				name := part
				if i > 0 {
					name = "d" + part
				}
				out = append(out, flagSpec{name: name, typ: "bool", singleDash: true})
			}
			return out
		}
		if idx := strings.IndexByte(syntax, '|'); idx > 0 {
			syntax = syntax[:idx]
		}
	}
	body := syntax[1:]
	namePart := body
	placeholder := ""
	if idx := strings.IndexAny(body, "[<"); idx >= 0 {
		namePart = strings.TrimSpace(body[:idx])
		placeholder = strings.TrimSpace(body[idx:])
	} else if idx := strings.IndexAny(body, " \t"); idx >= 0 {
		namePart = strings.TrimSpace(body[:idx])
		placeholder = strings.TrimSpace(body[idx:])
	}
	typ := "bool"
	repeatable := false
	if placeholder != "" {
		typ = cleanPlaceholder(placeholder)
		if namePart == "d" && placeholder == "[ddd]" {
			typ = "bool"
			repeatable = true
		}
	}
	return []flagSpec{{name: namePart, typ: typ, singleDash: true, repeatable: repeatable}}
}

// cleanPlaceholder strips optional brackets or angle brackets from a value
// placeholder such as <logfile> or [facility].
func cleanPlaceholder(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">") {
		s = strings.TrimSuffix(strings.TrimPrefix(s, "<"), ">")
	} else if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		s = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
	}
	return strings.TrimSpace(s)
}

// indexDoubleSpace returns the byte index of the first run of two or more
// spaces, or -1 when no such run exists.
func indexDoubleSpace(s string) int {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == ' ' && s[i+1] == ' ' {
			return i
		}
	}
	return -1
}
