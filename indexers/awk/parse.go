package awk

import (
	"strings"

	"spell/internal/helpadapter"
	"spell/internal/spellbook"
)

// doc is the parsed form of the captured awk help text.
type doc struct {
	usage []string
	prose []string
	flags []spellbook.Flag
}

// parseHelp parses one sanitized awk --help page. GNU awk lists each option
// row as a short spelling followed by a GNU long spelling without inline
// per-option descriptions.
func parseHelp(text string) doc {
	var d doc
	lines := strings.Split(text, "\n")
	group := ""
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(raw, "Usage:") {
			if body := strings.TrimSpace(strings.TrimPrefix(raw, "Usage:")); body != "" {
				d.usage = append(d.usage, body)
			}
			continue
		}
		if !strings.HasPrefix(trimmed, "-") && strings.Contains(trimmed, "options:") {
			switch {
			case strings.HasPrefix(trimmed, "POSIX options"):
				group = "POSIX standard option"
			case strings.HasPrefix(trimmed, "Short options"):
				group = "GNU awk extension option"
			}
			continue
		}
		if strings.HasPrefix(trimmed, "-") {
			if flag, ok := parseOptionRow(trimmed, group); ok {
				d.flags = append(d.flags, flag)
			}
			continue
		}
		if strings.Contains(trimmed, "pattern scanning and processing language") {
			d.prose = append(d.prose, trimmed)
			if i+1 < len(lines) {
				next := strings.TrimSpace(lines[i+1])
				if strings.HasPrefix(next, "By default") {
					d.prose = append(d.prose, next)
				}
			}
		}
	}
	d.flags = dedupeFlags(d.flags)
	return d
}

// parseOptionRow converts one row such as
// "-F fs   --field-separator=fs" into a single flag.
func parseOptionRow(line, desc string) (spellbook.Flag, bool) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return spellbook.Flag{}, false
	}
	longSpec := fields[len(fields)-1]
	if !strings.HasPrefix(longSpec, "--") {
		return spellbook.Flag{}, false
	}
	name, arg, ok := parseLongOption(longSpec)
	if !ok {
		return spellbook.Flag{}, false
	}
	short, shortArg := parseShortSpec(strings.Join(fields[:len(fields)-1], " "))
	if short == "" {
		return spellbook.Flag{}, false
	}
	if arg == "" {
		arg = shortArg
	}
	if arg == "" {
		arg = "bool"
	}
	if desc == "" {
		desc = "GNU awk option"
	}
	return spellbook.Flag{
		Name:        name,
		Short:       short,
		Type:        arg,
		Description: desc,
	}, true
}

// parseLongOption splits a GNU long option spelling into its name and
// optional value placeholder. Both --name=ARG and --name[=ARG] are handled.
func parseLongOption(spec string) (name, arg string, ok bool) {
	body := strings.TrimPrefix(spec, "--")
	idx := strings.IndexAny(body, "=[")
	if idx < 0 {
		return body, "", body != ""
	}
	name = body[:idx]
	rest := body[idx:]
	switch {
	case strings.HasPrefix(rest, "="):
		arg = rest[1:]
	case strings.HasPrefix(rest, "[="):
		arg = strings.TrimSuffix(rest[2:], "]")
	case strings.HasPrefix(rest, "["):
		arg = strings.TrimPrefix(strings.TrimSuffix(rest[1:], "]"), "=")
	}
	return name, trimQuotes(arg), name != ""
}

// parseShortSpec extracts the single-character alias and optional inline
// placeholder from a short option spelling.
func parseShortSpec(spec string) (short, arg string) {
	if !strings.HasPrefix(spec, "-") || len(spec) < 2 {
		return "", ""
	}
	short = spec[1:2]
	if short == "-" {
		return "", ""
	}
	rest := strings.TrimSpace(spec[2:])
	if rest == "" {
		return short, ""
	}
	switch {
	case strings.HasPrefix(rest, "[") && strings.HasSuffix(rest, "]"):
		rest = strings.TrimPrefix(rest[1:len(rest)-1], "=")
	case strings.HasPrefix(rest, "="):
		rest = rest[1:]
	}
	return short, trimQuotes(rest)
}

// trimQuotes removes a surrounding pair of single or double quotes.
func trimQuotes(s string) string {
	if len(s) < 2 {
		return s
	}
	if (s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"') {
		return s[1 : len(s)-1]
	}
	return s
}

// collapseSpaces trims and collapses all whitespace runs to single spaces.
func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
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
		Args:        usageArgs(),
		Flags:       d.flags,
	}
}

// usageArgs returns the program and input-file positional arguments shown by
// the two awk usage forms.
func usageArgs() []spellbook.Arg {
	return []spellbook.Arg{
		{
			Name:        "program",
			Required:    false,
			Description: "awk program text; required unless a program file is given with -f or program text with -e",
		},
		{
			Name:        "file",
			Required:    false,
			Variadic:    true,
			Description: "input files; reads standard input when none are given",
		},
	}
}
