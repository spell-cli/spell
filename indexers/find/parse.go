package find

import (
	"strings"

	"spell/internal/helpadapter"
	"spell/internal/spellbook"
)

// findGroup identifies a documented section of the find help page.
type findGroup int

const (
	groupNone findGroup = iota
	groupOperator
	groupPositional
	groupNormal
	groupTest
	groupAction
	groupCommon
)

// doc is the parsed form of the captured find help text.
type doc struct {
	usage []string
	prose []string
	flags []spellbook.Flag
}

// parseHelp parses one sanitized find --help page.
func parseHelp(text string) doc {
	var d doc
	group := groupNone
	inIntro := true
	for _, raw := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(raw, "Usage:") {
			if body := strings.TrimSpace(strings.TrimPrefix(raw, "Usage:")); body != "" {
				d.usage = append(d.usage, body)
				d.flags = append(d.flags, parseUsageFlags(body)...)
			}
			continue
		}
		if !strings.HasPrefix(raw, " ") {
			if strings.HasSuffix(trimmed, ":") {
				inIntro = false
				group = classifyGroup(trimmed)
				continue
			}
			if inIntro {
				d.prose = append(d.prose, trimmed)
			}
			continue
		}
		if group == groupNone {
			continue
		}
		if group == groupCommon {
			d.flags = append(d.flags, parseCommonLine(trimmed)...)
			continue
		}
		if group == groupOperator {
			d.flags = append(d.flags, parseOperatorLine(trimmed)...)
			continue
		}
		d.flags = append(d.flags, parseOptionTokens(trimmed, groupDescription(group))...)
	}
	d.flags = dedupeFlags(d.flags)
	return d
}

// classifyGroup maps a section heading to its option category.
func classifyGroup(trimmed string) findGroup {
	lower := strings.ToLower(trimmed)
	switch {
	case strings.HasPrefix(lower, "operators"):
		return groupOperator
	case strings.HasPrefix(lower, "positional options"):
		return groupPositional
	case strings.HasPrefix(lower, "normal options"):
		return groupNormal
	case strings.HasPrefix(lower, "tests"):
		return groupTest
	case strings.HasPrefix(lower, "actions"):
		return groupAction
	case strings.HasPrefix(lower, "other common options"):
		return groupCommon
	default:
		return groupNone
	}
}

// groupDescription returns the grounded category description for find
// options that the short help lists without individual descriptions.
func groupDescription(group findGroup) string {
	switch group {
	case groupPositional:
		return "Positional option (always true)"
	case groupNormal:
		return "Normal option (always true, specified before other expressions)"
	case groupTest:
		return "Test expression"
	case groupAction:
		return "Action"
	default:
		return "Find option"
	}
}

// parseUsageFlags extracts the options shown only in the find usage line,
// such as -H, -L, -P, -Olevel, and -D debugopts.
func parseUsageFlags(body string) []spellbook.Flag {
	tokens := usageTokens(body)
	if len(tokens) > 0 && tokens[0] == toolName {
		tokens = tokens[1:]
	}
	var flags []spellbook.Flag
	for _, tok := range tokens {
		inner := tok
		if strings.HasPrefix(inner, "[") && strings.HasSuffix(inner, "]") {
			inner = inner[1 : len(inner)-1]
		}
		if !strings.HasPrefix(inner, "-") || strings.HasPrefix(inner, "--") {
			continue
		}
		fields := strings.Fields(inner)
		if len(fields) == 0 {
			continue
		}
		name := strings.TrimPrefix(fields[0], "-")
		if !validFlagName(name) {
			continue
		}
		f := spellbook.Flag{
			Name:        name,
			SingleDash:  true,
			Type:        "bool",
			Description: "option documented in the find usage line",
		}
		switch name {
		case "D":
			f.Type = "debugopts"
			if len(fields) > 1 {
				f.Type = fields[1]
			}
			f.Description = "debug options; valid arguments are listed in the help text"
		case "Olevel":
			f.Description = "optimization level option from the usage line"
		}
		flags = append(flags, f)
	}
	return flags
}

// parseOperatorLine extracts single-dash boolean expression operators.
func parseOperatorLine(line string) []spellbook.Flag {
	var flags []spellbook.Flag
	for _, tok := range strings.Fields(line) {
		if !strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "--") {
			continue
		}
		name := tok[1:]
		if !validFlagName(name) {
			continue
		}
		typ := "bool"
		if name == "not" {
			typ = "EXPR"
		}
		flags = append(flags, spellbook.Flag{
			Name:        name,
			SingleDash:  true,
			Type:        typ,
			Description: "Expression operator",
		})
	}
	return flags
}

// parseCommonLine parses a line from the "Other common options" section,
// which pairs each option with an inline description.
func parseCommonLine(line string) []spellbook.Flag {
	spec := line
	desc := ""
	for i := 0; i+1 < len(line); i++ {
		if line[i] == ' ' && line[i+1] == ' ' {
			spec = strings.TrimSpace(line[:i])
			desc = strings.TrimSpace(line[i:])
			break
		}
	}
	if !strings.HasPrefix(spec, "--") {
		return nil
	}
	name := strings.TrimPrefix(spec, "--")
	if !validFlagName(name) {
		return nil
	}
	return []spellbook.Flag{{
		Name:        name,
		Type:        "bool",
		Description: desc,
	}}
}

// parseOptionTokens extracts single-dash options and their following value
// placeholders from one help line.
func parseOptionTokens(line, desc string) []spellbook.Flag {
	tokens := strings.Fields(line)
	var flags []spellbook.Flag
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if !strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "--") {
			continue
		}
		name := tok[1:]
		if !validFlagName(name) {
			continue
		}
		arg := "bool"
		switch name {
		case "regextype":
			arg = "TYPE"
		case "fprintf":
			if i+1 < len(tokens) && isPlaceholder(tokens[i+1]) {
				arg = tokens[i+1]
				if i+2 < len(tokens) && isPlaceholder(tokens[i+2]) {
					arg += " " + tokens[i+2]
				}
			}
		default:
			if i+1 < len(tokens) && isPlaceholder(tokens[i+1]) {
				arg = tokens[i+1]
			}
		}
		flags = append(flags, spellbook.Flag{
			Name:        name,
			SingleDash:  true,
			Type:        arg,
			Description: desc,
		})
	}
	return flags
}

// isPlaceholder reports whether a token is a value placeholder rather than
// another option or a symbolic operator token.
func isPlaceholder(token string) bool {
	if token == "" || strings.HasPrefix(token, "-") {
		return false
	}
	switch token {
	case ";", "+", "{}", "{", "}", "(", ")", "!", ",", "EXPR", "EXPR1", "EXPR2":
		return token == "EXPR"
	}
	return true
}

// validFlagName accepts flag names without dashes such as "name",
// "mtime", or "Olevel".
func validFlagName(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '_':
		case r == '-':
		default:
			return false
		}
	}
	return true
}

// usageTokens splits a usage line into tokens while keeping bracketed option
// groups such as [-D debugopts] together.
func usageTokens(line string) []string {
	var tokens []string
	i := 0
	for i < len(line) {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i >= len(line) {
			break
		}
		start := i
		depth := 0
		for i < len(line) {
			c := line[i]
			if c == '[' {
				depth++
			} else if c == ']' && depth > 0 {
				depth--
			}
			if (c == ' ' || c == '\t') && depth == 0 {
				break
			}
			i++
		}
		tokens = append(tokens, line[start:i])
	}
	return tokens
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

// collapseSpaces trims and collapses all whitespace runs to single spaces.
func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// buildEntry converts the parsed help text into the single root entry.
func buildEntry(meta metaFile, d doc) spellbook.Entry {
	summary := strings.TrimSpace(meta.Summary)
	if summary == "" {
		summary = toolSummary
	}
	explanation := collapseSpaces(strings.Join(d.prose, " "))
	explanation = helpadapter.TruncateText(explanation, maxExplanation)
	if explanation == "" {
		explanation = summary
	}
	synopsis := ""
	if len(d.usage) > 0 {
		synopsis = d.usage[0]
	}
	return spellbook.Entry{
		ID:          spellbook.NewID(toolID),
		Tool:        toolID,
		Summary:     summary,
		Intent:      rootIntent,
		Explanation: explanation,
		Synopsis:    synopsis,
		Usage:       append([]string(nil), d.usage...),
		Args:        usageArgs(d.usage),
		Flags:       d.flags,
	}
}

// usageArgs extracts the optional path and expression arguments from find's
// usage line.
func usageArgs(usage []string) []spellbook.Arg {
	if len(usage) == 0 {
		return nil
	}
	tokens := usageTokens(usage[0])
	if len(tokens) > 0 && tokens[0] == toolName {
		tokens = tokens[1:]
	}
	var args []spellbook.Arg
	for _, tok := range tokens {
		optional := false
		body := tok
		if strings.HasPrefix(body, "[") && strings.HasSuffix(body, "]") {
			optional = true
			body = body[1 : len(body)-1]
		}
		if strings.HasPrefix(body, "-") {
			continue
		}
		variadic := strings.HasSuffix(body, "...")
		name := strings.TrimSuffix(body, "...")
		if name == "" {
			continue
		}
		arg := spellbook.Arg{Name: name, Required: !optional, Variadic: variadic}
		switch name {
		case "path":
			arg.Description = "starting paths to search; defaults to the current directory"
		case "expression":
			arg.Description = "expression selecting files and actions; defaults to -print"
		}
		args = append(args, arg)
	}
	return args
}
