package nikto

import (
	"regexp"
	"strings"

	"spell/internal/spellbook"
)

// parsedHelp is the structured form of the captured Nikto help output.
type parsedHelp struct {
	synopsis string
	usage    []string
	args     []spellbook.Arg
	flags    []spellbook.Flag
}

var (
	// optionLineRe matches a Nikto single-dash option line. A trailing plus
	// marks options that require a value.
	optionLineRe = regexp.MustCompile(`^ {4,}-([A-Za-z0-9][A-Za-z0-9-]*)(\+?)\s{2,}(\S.*)$`)
	// usageLineRe matches an optional Usage line if a capture includes one.
	usageLineRe = regexp.MustCompile(`^Usage:\s*(.+)$`)
)

// parseHelp extracts options and descriptions from sanitized Nikto help text.
// Continuation lines under an option are appended to that option's
// description so enumerated values stay searchable and readable.
func parseHelp(text string) parsedHelp {
	var parsed parsedHelp
	seen := make(map[string]bool)
	lastFlag := -1
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, " ")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if m := usageLineRe.FindStringSubmatch(trimmed); m != nil {
			synopsis := strings.TrimSpace(m[1])
			if synopsis != "" {
				if parsed.synopsis == "" {
					parsed.synopsis = synopsis
				}
				parsed.usage = append(parsed.usage, synopsis)
			}
			continue
		}
		if m := optionLineRe.FindStringSubmatch(line); m != nil {
			name := m[1]
			requiresValue := m[2] == "+"
			description := strings.TrimSpace(m[3])
			if seen[name] {
				lastFlag = -1
				continue
			}
			seen[name] = true
			typ := "bool"
			if requiresValue {
				typ = "value"
			}
			parsed.flags = append(parsed.flags, spellbook.Flag{
				Name:        name,
				Type:        typ,
				Description: description,
				SingleDash:  true,
			})
			lastFlag = len(parsed.flags) - 1
			continue
		}
		// The footer line explains the plus marker rather than an option.
		if strings.HasPrefix(trimmed, "+ requires a value") {
			lastFlag = -1
			continue
		}
		if lastFlag >= 0 && leadingSpaces(line) > 4 {
			parsed.flags[lastFlag].Description = joinText(parsed.flags[lastFlag].Description, trimmed)
		}
	}
	return parsed
}

// joinText appends a continuation fragment with a semicolon when the previous
// fragment is already a description sentence, otherwise with a space.
func joinText(a, b string) string {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "; " + b
}

// leadingSpaces counts leading space characters on a line.
func leadingSpaces(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}
