package sqlmap

import (
	"regexp"
	"strings"

	"spell/internal/spellbook"
)

// parsedHelp is the structured form of the captured sqlmap -hh output.
type parsedHelp struct {
	synopsis string
	usage    []string
	args     []spellbook.Arg
	flags    []spellbook.Flag
	headings []string
}

var (
	// sectionHeadingRe matches category headings such as "  Target:".
	sectionHeadingRe = regexp.MustCompile(`^ {2}([A-Z][A-Za-z0-9 /-]*):$`)
	// optionLineRe matches an indented option specification followed by at
	// least two spaces and its description. Top-level options use two spaces
	// of indentation and section options use four.
	optionLineRe = regexp.MustCompile(`^ {2,4}(-\S.*?)\s{2,}(\S.*)$`)
)

// truncatedLongNames maps the two long option names that sqlmap 1.8.4
// truncates in its own help output to their real names. They are verified
// against the installed sqlmap option parser and the descriptions in the
// captured help.
var truncatedLongNames = map[string]string{
	"user..": "user-agent",
	"hea..":  "header",
}

// parseHelp extracts the synopsis, usage, options, and category headings from
// sanitized sqlmap help text.
func parseHelp(text string) parsedHelp {
	var parsed parsedHelp
	seenFlags := make(map[string]bool)
	seenHeadings := make(map[string]bool)
	lastFlag := -1
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, " ")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			lastFlag = -1
			continue
		}
		if strings.HasPrefix(trimmed, "Usage:") && !strings.HasPrefix(line, " ") {
			synopsis := strings.TrimSpace(strings.TrimPrefix(trimmed, "Usage:"))
			if synopsis != "" {
				if parsed.synopsis == "" {
					parsed.synopsis = synopsis
				}
				parsed.usage = append(parsed.usage, synopsis)
			}
			lastFlag = -1
			continue
		}
		if m := sectionHeadingRe.FindStringSubmatch(line); m != nil {
			heading := strings.TrimSpace(m[1])
			if heading != "" && !seenHeadings[heading] {
				seenHeadings[heading] = true
				parsed.headings = append(parsed.headings, heading)
			}
			lastFlag = -1
			continue
		}
		if m := optionLineRe.FindStringSubmatch(line); m != nil {
			flags := parseOptionSpec(m[1], strings.TrimSpace(m[2]))
			for _, flag := range flags {
				if flag.Name == "" || seenFlags[flag.Name] {
					continue
				}
				seenFlags[flag.Name] = true
				parsed.flags = append(parsed.flags, flag)
			}
			if len(parsed.flags) > 0 {
				lastFlag = len(parsed.flags) - 1
			}
			continue
		}
		// Continuation lines of a wrapped option description are indented
		// further than the option column.
		if lastFlag >= 0 && leadingSpaces(line) > 4 {
			parsed.flags[lastFlag].Description = joinText(parsed.flags[lastFlag].Description, trimmed)
			continue
		}
	}
	parsed.args = usageArgs(parsed.usage)
	return parsed
}

// parseOptionSpec converts one captured option specification such as
// "-u URL, --url=URL" into one spellbook.Flag. Short-only and single-dash
// multi-character options keep SingleDash so display renders them faithfully.
func parseOptionSpec(spec, description string) []spellbook.Flag {
	var shortName string
	var shortPlaceholder string
	var longName string
	var longPlaceholder string
	for _, part := range strings.Split(spec, ",") {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) == 0 {
			continue
		}
		token := fields[0]
		placeholder := strings.Join(fields[1:], " ")
		switch {
		case strings.HasPrefix(token, "--"):
			name, value := splitOptionValue(strings.TrimPrefix(token, "--"))
			name = translateTruncatedLong(name)
			if name != "" {
				longName = name
				if value != "" {
					longPlaceholder = value
				} else {
					longPlaceholder = placeholder
				}
			}
		case strings.HasPrefix(token, "-"):
			name, value := splitOptionValue(strings.TrimPrefix(token, "-"))
			if len([]rune(name)) == 1 {
				shortName = name
				if value != "" {
					shortPlaceholder = value
				} else {
					shortPlaceholder = placeholder
				}
			} else if name != "" {
				// Single-dash multi-character option such as -hh.
				return []spellbook.Flag{{
					Name:        name,
					Type:        valueOrBool(value, placeholder),
					Description: description,
					SingleDash:  true,
				}}
			}
		}
	}
	flag := spellbook.Flag{Description: description}
	switch {
	case longName != "":
		flag.Name = longName
		flag.Short = shortName
		flag.Type = valueOrBool(longPlaceholder, shortPlaceholder)
	case shortName != "":
		// A short option without a documented long alias is displayed with
		// its original single dash.
		flag.Name = shortName
		flag.Type = valueOrBool(shortPlaceholder, "")
		flag.SingleDash = true
	}
	return []spellbook.Flag{flag}
}

// splitOptionValue splits "name=placeholder" or "name[=placeholder]" into its
// bare name and optional placeholder.
func splitOptionValue(token string) (name, placeholder string) {
	if idx := strings.Index(token, "="); idx >= 0 {
		name = strings.TrimSpace(token[:idx])
		placeholder = strings.TrimRight(strings.TrimSpace(token[idx+1:]), "]")
		return name, placeholder
	}
	if idx := strings.Index(token, "["); idx >= 0 {
		name = strings.TrimSpace(token[:idx])
		return name, ""
	}
	return strings.TrimSpace(token), ""
}

// translateTruncatedLong expands a long option name truncated with trailing
// dots in sqlmap's help output when the full name is known.
func translateTruncatedLong(name string) string {
	if full, ok := truncatedLongNames[name]; ok {
		return full
	}
	return name
}

// valueOrBool picks the first non-empty placeholder or "bool" when the option
// takes no documented value.
func valueOrBool(primary, secondary string) string {
	if primary != "" {
		return primary
	}
	if secondary != "" {
		return secondary
	}
	return "bool"
}

// usageArgs extracts positional arguments from usage lines. sqlmap's usage
// line only documents [options], so no positional arguments are produced.
func usageArgs(usage []string) []spellbook.Arg {
	var args []spellbook.Arg
	seen := make(map[string]bool)
	for _, line := range usage {
		for _, token := range strings.Fields(line) {
			if token == "[options]" || token == "sqlmap" || token == "python3" || strings.HasPrefix(token, "-") {
				continue
			}
			if strings.HasPrefix(token, "[") && strings.HasSuffix(token, "]") {
				token = token[1 : len(token)-1]
			}
			if token == "" || seen[token] {
				continue
			}
			seen[token] = true
			args = append(args, spellbook.Arg{Name: token})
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

// leadingSpaces counts leading space characters on a line.
func leadingSpaces(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}
