package grep

import (
	"strings"

	"spell/internal/helpadapter"
	"spell/internal/spellbook"
)

// doc is the parsed form of the captured grep help text.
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

// parseHelp parses one sanitized grep --help page.
func parseHelp(text string) doc {
	var d doc
	lines := strings.Split(text, "\n")
	var lastFlags []int
	var pending []int

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			lastFlags = nil
			pending = nil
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
			// Unindented lines are section headings or explanatory prose.
			if !strings.HasSuffix(trimmed, ":") {
				d.prose = append(d.prose, trimmed)
			}
			lastFlags = nil
			continue
		}
		if strings.HasPrefix(trimmed, "-") {
			spec, desc, trailingComma := splitOptionHeader(trimmed)
			flags := parseOptionSpec(spec, desc)
			if len(flags) == 0 {
				continue
			}
			if len(pending) > 0 && desc != "" {
				// A comma-ended option line such as --color[=WHEN],
				// shares its description with the following alias line.
				for _, idx := range pending {
					d.flags[idx].Description = joinDesc(d.flags[idx].Description, desc)
				}
				merged := append([]int{}, pending...)
				pending = nil
				start := len(d.flags)
				d.flags = append(d.flags, flags...)
				for i := start; i < len(d.flags); i++ {
					merged = append(merged, i)
				}
				lastFlags = merged
				continue
			}
			start := len(d.flags)
			d.flags = append(d.flags, flags...)
			indices := make([]int, 0, len(flags))
			for i := start; i < len(d.flags); i++ {
				indices = append(indices, i)
			}
			lastFlags = indices
			if trailingComma && desc == "" {
				pending = indices
			} else {
				pending = nil
			}
			continue
		}
		if len(lastFlags) > 0 {
			for _, idx := range lastFlags {
				d.flags[idx].Description = joinDesc(d.flags[idx].Description, trimmed)
			}
			continue
		}
		d.prose = append(d.prose, trimmed)
	}
	d.flags = dedupeFlags(d.flags)
	return d
}

// splitOptionHeader separates an option specification from its description.
// grep separates the two columns with two or more spaces. A trailing comma on
// the specification marks an alias continued on the next line.
func splitOptionHeader(line string) (spec, desc string, trailingComma bool) {
	spec = line
	for i := 0; i+1 < len(line); i++ {
		if line[i] == ' ' && line[i+1] == ' ' {
			spec = strings.TrimSpace(line[:i])
			desc = strings.TrimSpace(line[i:])
			break
		}
	}
	if strings.HasSuffix(spec, ",") {
		trailingComma = true
		spec = strings.TrimSuffix(spec, ",")
	}
	return spec, desc, trailingComma
}

// parseOptionSpec converts one comma-separated option specification into
// flags. Long spellings become separate flags when they are documented
// aliases, such as --quiet and --silent.
func parseOptionSpec(spec, desc string) []spellbook.Flag {
	var longs []optionPart
	var shorts []string
	var singleDash []optionPart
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
			body := strings.TrimPrefix(piece, "-")
			if len(body) == 1 {
				shorts = append(shorts, body)
			} else if body != "" {
				singleDash = append(singleDash, optionPart{name: body})
			}
		}
	}

	var flags []spellbook.Flag
	if len(longs) > 0 {
		short := ""
		if len(shorts) > 0 {
			short = shorts[0]
		}
		for i, lp := range longs {
			f := spellbook.Flag{Name: lp.name, Type: lp.arg, Description: desc}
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
				flags = append(flags, spellbook.Flag{Name: extra, SingleDash: true, Type: "bool", Description: desc})
			}
		}
		return flags
	}
	for _, sp := range singleDash {
		f := spellbook.Flag{Name: sp.name, SingleDash: true, Type: sp.arg, Description: desc}
		if f.Name == "NUM" {
			f.Type = "int"
		}
		if f.Type == "" {
			f.Type = "bool"
		}
		flags = append(flags, f)
	}
	for _, short := range shorts {
		flags = append(flags, spellbook.Flag{Name: short, SingleDash: true, Type: "bool", Description: desc})
	}
	return flags
}

// parseLongOption splits a long option spelling into its name and optional
// value placeholder. Both --name=ARG and --name[=ARG] forms are supported.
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
		Args:        usageArgs(d.usage),
		Flags:       d.flags,
	}
}

// usageArgs extracts positional arguments from grep's usage line:
// PATTERNS is required and FILE is an optional variadic tail.
func usageArgs(usage []string) []spellbook.Arg {
	if len(usage) == 0 {
		return nil
	}
	tokens := strings.Fields(usage[0])
	if len(tokens) > 0 && tokens[0] == toolName {
		tokens = tokens[1:]
	}
	var args []spellbook.Arg
	seen := make(map[string]bool)
	for _, tok := range tokens {
		if strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "[OPTION") {
			continue
		}
		name := tok
		variadic := strings.HasSuffix(name, "...")
		name = strings.TrimSuffix(name, "...")
		optional := false
		if strings.HasPrefix(name, "[") && strings.HasSuffix(name, "]") {
			optional = true
			name = name[1 : len(name)-1]
		}
		if strings.HasPrefix(name, "<") && strings.HasSuffix(name, ">") {
			name = name[1 : len(name)-1]
		}
		if name == "" || strings.HasPrefix(name, "-") || name == "OPTION" || name == "OPTIONS" || seen[name] {
			continue
		}
		seen[name] = true
		arg := spellbook.Arg{Name: name, Required: !optional, Variadic: variadic}
		switch name {
		case "PATTERNS":
			arg.Description = "search patterns; multiple patterns can be separated by newlines"
		case "FILE":
			arg.Description = "files to search"
		}
		args = append(args, arg)
	}
	return args
}
