package openssl

import (
	"regexp"
	"strings"

	"spell/internal/spellbook"
)

// parsedHelp is the structured form of one captured "openssl <cmd> -help"
// page.
type parsedHelp struct {
	Usage    []string
	Synopsis string
	Flags    []spellbook.Flag
	Args     []spellbook.Arg
	Prose    []string
}

// optionRe splits an option row into name, optional value placeholder, and
// description. Rows are printed as " -in infile   Input file".
var optionRe = regexp.MustCompile(`^ -(\S+)(?: (\S+))?\s{2,}(.*)$`)

// paramRe splits a Parameters row into name and description. Rows are printed
// as " certreq   Certificate requests to be signed (optional)".
var paramRe = regexp.MustCompile(`^ (\S+)\s{2,}(.*)$`)

// paramRow is one raw row from a Parameters section.
type paramRow struct {
	name        string
	description string
	required    bool
	variadic    bool
}

// parseCommandHelp extracts usage, flags, positional arguments, and prose
// from one sanitized OpenSSL subcommand help page.
func parseCommandHelp(cmd, text string) parsedHelp {
	lines := strings.Split(text, "\n")
	var p parsedHelp
	var params []paramRow
	section := ""
	lastFlag := -1
	lastParam := -1

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			lastFlag = -1
			lastParam = -1
			continue
		}
		if !strings.HasPrefix(raw, " ") {
			lastFlag = -1
			lastParam = -1
			if strings.HasPrefix(trimmed, "Usage:") {
				usage := collapseSpaces(strings.TrimSpace(strings.TrimPrefix(trimmed, "Usage:")))
				if usage != "" {
					p.Usage = appendUnique(p.Usage, usage)
					if p.Synopsis == "" {
						p.Synopsis = usage
					}
				}
				// Some commands list options immediately after the usage
				// line without a section heading (for example cms).
				section = "options"
				continue
			}
			if trimmed == "Valid options are:" {
				section = "options"
				continue
			}
			if strings.HasSuffix(trimmed, ":") {
				if strings.EqualFold(trimmed, "Parameters:") {
					section = "parameters"
				} else {
					section = "options"
				}
				continue
			}
			p.Prose = append(p.Prose, trimmed)
			section = ""
			continue
		}

		switch section {
		case "options":
			if strings.HasPrefix(raw, " -") {
				m := optionRe.FindStringSubmatch(raw)
				if m == nil {
					lastFlag = -1
					continue
				}
				flag := buildFlag(m[1], m[2], m[3])
				if flag.Name == "" {
					lastFlag = -1
					continue
				}
				if hasFlag(p.Flags, flag.Name) {
					lastFlag = -1
					continue
				}
				p.Flags = append(p.Flags, flag)
				lastFlag = len(p.Flags) - 1
				continue
			}
			if lastFlag >= 0 {
				p.Flags[lastFlag].Description = joinSpaces(p.Flags[lastFlag].Description, trimmed)
			}
		case "parameters":
			if m := paramRe.FindStringSubmatch(raw); m != nil {
				row := buildParamRow(m[1], m[2])
				if row.name == "" {
					lastParam = -1
					continue
				}
				params = append(params, row)
				lastParam = len(params) - 1
				continue
			}
			if lastParam >= 0 {
				params[lastParam].description = joinSpaces(params[lastParam].description, trimmed)
				lower := strings.ToLower(trimmed)
				if strings.Contains(lower, "optional") {
					params[lastParam].required = false
				}
			}
		}
	}

	p.Args = mergeArgs(params, usagePositionals(p.Usage, cmd))
	return p
}

// buildFlag converts an option row into a single-dash flag. OpenSSL spells
// every option with one dash, so SingleDash is always set.
func buildFlag(rawName, placeholder, description string) spellbook.Flag {
	name := rawName
	repeatable := false
	if strings.HasSuffix(name, "...") {
		name = strings.TrimSuffix(name, "...")
		repeatable = true
	}
	if name == "" {
		return spellbook.Flag{}
	}
	flag := spellbook.Flag{
		Name:        name,
		Type:        flagType(placeholder),
		Description: collapseSpaces(description),
		SingleDash:  true,
		Repeatable:  repeatable,
	}
	lower := strings.ToLower(flag.Description)
	if strings.Contains(lower, "multiple times") || strings.Contains(lower, "more than once") {
		flag.Repeatable = true
	}
	return flag
}

// flagType normalizes an OpenSSL value placeholder to a simple flag type.
func flagType(placeholder string) string {
	p := strings.ToLower(strings.TrimSpace(placeholder))
	if p == "" {
		return "bool"
	}
	if strings.Contains(p, "int") || strings.Contains(p, "nonneg") {
		return "int"
	}
	return "string"
}

// hasFlag reports whether name is already present in flags.
func hasFlag(flags []spellbook.Flag, name string) bool {
	for _, f := range flags {
		if f.Name == name {
			return true
		}
	}
	return false
}

// buildParamRow converts a Parameters row into a raw parameter entry.
func buildParamRow(name, description string) paramRow {
	variadic := strings.HasSuffix(name, "...")
	name = strings.TrimSuffix(name, "...")
	desc := collapseSpaces(description)
	lower := strings.ToLower(desc)
	required := !strings.Contains(lower, "optional")
	if strings.Contains(lower, "one or more") {
		variadic = true
	}
	return paramRow{
		name:        name,
		description: desc,
		required:    required,
		variadic:    variadic,
	}
}

// usagePositionals extracts positional arguments from documented usage lines.
func usagePositionals(usage []string, cmd string) []spellbook.Arg {
	var args []spellbook.Arg
	index := make(map[string]int)
	for _, line := range usage {
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[0] == toolName {
			fields = fields[1:]
		}
		if len(fields) > 0 && fields[0] == cmd {
			fields = fields[1:]
		}
		for _, tok := range fields {
			if tok == "[options]" || tok == "[OPTIONS]" || strings.HasPrefix(tok, "-") || tok == "|" {
				continue
			}
			optional := false
			if strings.HasPrefix(tok, "[") && strings.HasSuffix(tok, "]") {
				optional = true
				tok = tok[1 : len(tok)-1]
			}
			variadic := false
			for strings.HasSuffix(tok, "...") {
				variadic = true
				tok = strings.TrimSuffix(tok, "...")
			}
			tok = strings.TrimSpace(tok)
			if tok == "" || strings.HasPrefix(tok, "-") {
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

// mergeArgs combines Parameters rows with usage-derived positional arguments.
// Parameters supply descriptions and ordering; usage lines supply optionality
// and variadic markers and add any arguments missing from Parameters.
func mergeArgs(params []paramRow, usageArgs []spellbook.Arg) []spellbook.Arg {
	if len(params) == 0 {
		return usageArgs
	}
	usageByName := make(map[string]spellbook.Arg, len(usageArgs))
	for _, a := range usageArgs {
		usageByName[a.Name] = a
	}
	merged := make([]spellbook.Arg, 0, len(params)+len(usageArgs))
	seen := make(map[string]bool, len(params))
	for _, row := range params {
		arg := spellbook.Arg{
			Name:        row.name,
			Description: row.description,
			Required:    row.required,
			Variadic:    row.variadic,
		}
		if u, ok := usageByName[row.name]; ok {
			arg.Required = arg.Required && u.Required
			arg.Variadic = arg.Variadic || u.Variadic
		}
		merged = append(merged, arg)
		seen[row.name] = true
	}
	for _, u := range usageArgs {
		if seen[u.Name] {
			continue
		}
		merged = append(merged, u)
		seen[u.Name] = true
	}
	return merged
}

// appendUnique appends value when it is not already present.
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

// joinSpaces joins two text fragments into normalized single-space text.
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
