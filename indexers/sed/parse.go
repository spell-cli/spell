package sed

import (
	"strings"

	"spell/internal/helpadapter"
	"spell/internal/spellbook"
)

// doc is the parsed form of the captured sed help text.
type doc struct {
	usage []string
	prose []string
	flags []spellbook.Flag
}

// optionPart is one parsed option spelling with its optional placeholder.
type optionPart struct {
	name string
	arg  string
}

// parseHelp parses one sanitized sed --help page. sed puts descriptions on
// the indented lines following each option header.
func parseHelp(text string) doc {
	var d doc
	var lastFlags []int
	for _, raw := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			lastFlags = nil
			continue
		}
		if strings.HasPrefix(raw, "Usage:") {
			if body := strings.TrimSpace(strings.TrimPrefix(raw, "Usage:")); body != "" {
				d.usage = append(d.usage, body)
			}
			lastFlags = nil
			continue
		}
		if !strings.HasPrefix(raw, " ") {
			// Unindented lines are explanatory prose.
			d.prose = append(d.prose, trimmed)
			lastFlags = nil
			continue
		}
		if strings.HasPrefix(trimmed, "-") {
			spec, desc := splitOptionHeader(trimmed)
			flags := parseOptionSpec(spec, desc)
			if len(flags) == 0 {
				continue
			}
			start := len(d.flags)
			d.flags = append(d.flags, flags...)
			lastFlags = nil
			for i := start; i < len(d.flags); i++ {
				lastFlags = append(lastFlags, i)
			}
			continue
		}
		if len(lastFlags) > 0 {
			for _, idx := range lastFlags {
				d.flags[idx].Description = joinDesc(d.flags[idx].Description, trimmed)
			}
		}
	}
	d.flags = dedupeFlags(d.flags)
	return d
}

// splitOptionHeader separates an option specification from an optional
// inline description, which sed indents with two or more spaces.
func splitOptionHeader(line string) (spec, desc string) {
	spec = line
	for i := 0; i+1 < len(line); i++ {
		if line[i] == ' ' && line[i+1] == ' ' {
			spec = strings.TrimSpace(line[:i])
			desc = strings.TrimSpace(line[i:])
			break
		}
	}
	return spec, desc
}

// parseOptionSpec converts one comma-separated option specification into
// flags. Multiple long spellings become separate flags, and additional short
// aliases such as -r become single-dash flags.
func parseOptionSpec(spec, desc string) []spellbook.Flag {
	var longs []optionPart
	var shorts []optionPart
	for _, raw := range strings.Split(spec, ",") {
		piece := strings.TrimSpace(raw)
		if piece == "" {
			continue
		}
		switch {
		case strings.HasPrefix(piece, "--"):
			if name, arg, ok := parseLongOption(piece); ok {
				longs = append(longs, optionPart{name: name, arg: arg})
			}
		case strings.HasPrefix(piece, "-"):
			if short, arg, ok := parseShortOption(piece); ok {
				shorts = append(shorts, optionPart{name: short, arg: arg})
			}
		}
	}

	var flags []spellbook.Flag
	if len(longs) > 0 {
		short := ""
		if len(shorts) > 0 {
			short = shorts[0].name
		}
		for i, lp := range longs {
			arg := lp.arg
			if arg == "" && i == 0 && len(shorts) > 0 {
				arg = shorts[0].arg
			}
			f := spellbook.Flag{Name: lp.name, Type: arg, Description: desc}
			if f.Type == "" {
				f.Type = "bool"
			}
			if i == 0 && short != "" {
				f.Short = short
			}
			flags = append(flags, f)
		}
		if len(shorts) > 1 {
			for _, extra := range shorts[1:] {
				typ := extra.arg
				if typ == "" {
					typ = "bool"
				}
				flags = append(flags, spellbook.Flag{
					Name:        extra.name,
					SingleDash:  true,
					Type:        typ,
					Description: desc,
				})
			}
		}
		return flags
	}
	for _, sp := range shorts {
		typ := sp.arg
		if typ == "" {
			typ = "bool"
		}
		flags = append(flags, spellbook.Flag{
			Name:        sp.name,
			SingleDash:  true,
			Type:        typ,
			Description: desc,
		})
	}
	return flags
}

// parseLongOption splits a long option spelling into its name and optional
// value placeholder.
func parseLongOption(piece string) (name, arg string, ok bool) {
	body := strings.TrimPrefix(piece, "--")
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
	}
	return name, arg, name != ""
}

// parseShortOption splits a short option spelling such as "-e script" or
// "-i[SUFFIX]" into its single-character alias and optional placeholder.
func parseShortOption(piece string) (short, arg string, ok bool) {
	body := strings.TrimPrefix(piece, "-")
	if body == "" {
		return "", "", false
	}
	short = body[:1]
	if short == "-" {
		return "", "", false
	}
	rest := strings.TrimSpace(body[1:])
	if rest == "" {
		return short, "", true
	}
	if strings.HasPrefix(rest, "[") && strings.HasSuffix(rest, "]") {
		rest = strings.TrimPrefix(rest[1:len(rest)-1], "=")
	}
	if len(rest) >= 2 && (rest[0] == '\'' || rest[0] == '"') && rest[len(rest)-1] == rest[0] {
		rest = rest[1 : len(rest)-1]
	}
	return short, rest, true
}

// joinDesc concatenates description fragments with normalized spacing.
func joinDesc(a, b string) string {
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

// usageArgs returns the script and input-file positional arguments described
// by sed's usage line and trailing help paragraph.
func usageArgs() []spellbook.Arg {
	return []spellbook.Arg{
		{
			Name:        "script",
			Required:    false,
			Description: "script to execute; required when no -e, --expression, -f, or --file option is given",
		},
		{
			Name:        "input-file",
			Required:    false,
			Variadic:    true,
			Description: "input files; standard input is read when none are given",
		},
	}
}
