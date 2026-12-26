package nc

import (
	"strings"

	"spell/internal/spellbook"
)

// maxExplanation caps the generated explanation length in runes.
const maxExplanation = 2000

// parsedUsage holds the logical usage lines extracted from nc -h output.
type parsedUsage struct {
	synopsis string
	usage    []string
}

// parseUsage joins the wrapped nc usage lines into one logical command.
func parseUsage(text string) parsedUsage {
	var out parsedUsage
	started := false
	current := ""
	flush := func() {
		current = strings.Join(strings.Fields(current), " ")
		if current == "" {
			return
		}
		if out.synopsis == "" {
			out.synopsis = current
		}
		out.usage = append(out.usage, current)
		current = ""
	}
	for _, raw := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(raw)
		if !started {
			lower := strings.ToLower(trimmed)
			if strings.HasPrefix(lower, "usage:") {
				current = strings.TrimSpace(trimmed[len("usage:"):])
				started = true
			}
			continue
		}
		if trimmed == "" {
			break
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "usage:") {
			flush()
			current = strings.TrimSpace(trimmed[len("usage:"):])
			continue
		}
		lead := leadingSpaces(raw)
		if strings.HasPrefix(trimmed, toolName+" ") && lead <= 7 {
			flush()
			current = trimmed
			continue
		}
		if strings.HasPrefix(trimmed, "[") || (lead >= 8 && !isUpperASCII(trimmed[0])) {
			if current != "" {
				current += " " + trimmed
			}
			continue
		}
		break
	}
	flush()
	return out
}

// buildEntry converts the parsed fixtures into the single root entry.
func buildEntry(meta metaFile, helpText, man string, examples []spellbook.Example) spellbook.Entry {
	usage := parseUsage(helpText)
	summary := strings.TrimSpace(meta.Summary)
	if summary == "" {
		summary = toolSummary
	}
	explanation := manProseBefore(manSection(man, "DESCRIPTION"), "Common uses include:")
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
		Args:        ncArgs(),
		Flags:       parseManFlags(man),
		Examples:    examples,
		SourceRef:   "fixture:nc",
	}
}

// ncArgs returns the documented optional destination and port arguments.
func ncArgs() []spellbook.Arg {
	return []spellbook.Arg{
		{
			Name:        "destination",
			Type:        "destination",
			Description: "Destination IP address, symbolic hostname, or Unix-domain socket path; optional in listen mode.",
		},
		{
			Name:        "port",
			Type:        "port",
			Description: "Destination port number, service name, or port range nn-mm; optional for Unix-domain sockets.",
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

// isUpperASCII reports whether b is an ASCII uppercase letter.
func isUpperASCII(b byte) bool { return b >= 'A' && b <= 'Z' }

// truncateText limits s to max runes, appending an ellipsis when cut.
func truncateText(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return strings.TrimSpace(string(runes[:max])) + "..."
}

// flagAccumulator collects one documented option and its wrapped description.
type flagAccumulator struct {
	name  string
	typ   string
	parts []string
}

// parseManFlags parses the option list inside the nc man page DESCRIPTION.
// nc options are single-dash single-letter flags, so each flag is stored with
// SingleDash set and no separate short alias.
func parseManFlags(man string) []spellbook.Flag {
	section := optionsSection(man)
	var ordered []*flagAccumulator
	byName := make(map[string]*flagAccumulator)
	var current *flagAccumulator
	for _, raw := range strings.Split(section, "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		lead := leadingSpaces(raw)
		if lead == 7 && strings.HasPrefix(trimmed, "-") {
			name, placeholder, inline, ok := parseOptionHeader(trimmed)
			if ok {
				acc, exists := byName[name]
				if !exists {
					acc = &flagAccumulator{name: name}
					byName[name] = acc
					ordered = append(ordered, acc)
				}
				if acc.typ == "" && placeholder != "" {
					acc.typ = placeholder
				}
				if inline != "" {
					acc.parts = append(acc.parts, inline)
				}
				current = acc
				continue
			}
		}
		if current == nil {
			continue
		}
		if lead >= 15 {
			current.parts = append(current.parts, trimmed)
			continue
		}
		if lead < 8 {
			current = nil
		}
	}
	flags := make([]spellbook.Flag, 0, len(ordered))
	for _, acc := range ordered {
		typ := acc.typ
		if typ == "" {
			typ = "bool"
		}
		flags = append(flags, spellbook.Flag{
			Name:        acc.name,
			Type:        typ,
			Description: joinWrapped(acc.parts),
			SingleDash:  true,
		})
	}
	return flags
}

// optionsSection returns the option list that the nc man page places inside
// DESCRIPTION after "The options are as follows:".
func optionsSection(man string) string {
	if section := manSection(man, "OPTIONS"); strings.TrimSpace(section) != "" {
		return section
	}
	desc := manSection(man, "DESCRIPTION")
	const marker = "The options are as follows:"
	if idx := strings.Index(desc, marker); idx >= 0 {
		return desc[idx+len(marker):]
	}
	return ""
}

// parseOptionHeader parses one nc option header line such as "-I length" or
// "-M ttl  Set the TTL / hop limit of outgoing packets.".
func parseOptionHeader(trimmed string) (name, placeholder, inline string, ok bool) {
	if len(trimmed) < 2 || trimmed[0] != '-' || trimmed[1] == '-' {
		return "", "", "", false
	}
	name = trimmed[1:2]
	after := trimmed[2:]
	if after != "" && after[0] != ' ' {
		return "", "", "", false
	}
	spaces := len(after) - len(strings.TrimLeft(after, " "))
	body := strings.TrimLeft(after, " ")
	if body == "" {
		return name, "", "", true
	}
	if spaces >= 2 {
		return name, "", strings.TrimSpace(body), true
	}
	if idx := indexDoubleSpace(body); idx >= 0 {
		return name, strings.TrimSpace(body[:idx]), strings.TrimSpace(body[idx:]), true
	}
	return name, strings.TrimSpace(body), "", true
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
