package nmap

import (
	"errors"
	"regexp"
	"strings"

	"spell/internal/spellbook"
)

// doc is the parsed form of the captured nmap help and man page fixtures.
type doc struct {
	synopsis    string
	usage       []string
	description string
	flags       []spellbook.Flag
	args        []spellbook.Arg
}

// headingSpec is one option extracted from an nmap man page heading.
type headingSpec struct {
	name        string
	singleDash  bool
	placeholder string
	inline      string
	short       string
}

// optionRe matches an option at the start of a heading clause.
var optionRe = regexp.MustCompile(`^(-{1,2})([A-Za-z0-9#][A-Za-z0-9._-]*)(.*)$`)

// nmapTypes maps option names to concise value types.
var nmapTypes = map[string]string{
	"p":                   "ports",
	"exclude-ports":       "ports",
	"exclude":             "hosts",
	"excludefile":         "file",
	"iL":                  "file",
	"iR":                  "hosts",
	"dns-servers":         "servers",
	"PS":                  "ports",
	"PA":                  "ports",
	"PU":                  "ports",
	"PY":                  "ports",
	"PO":                  "protocols",
	"sI":                  "host:port",
	"b":                   "host",
	"port-ratio":          "ratio",
	"top-ports":           "count",
	"version-intensity":   "level",
	"max-os-tries":        "count",
	"script":              "scripts",
	"script-args":         "args",
	"script-args-file":    "file",
	"script-help":         "scripts",
	"min-hostgroup":       "size",
	"max-hostgroup":       "size",
	"min-parallelism":     "numprobes",
	"max-parallelism":     "numprobes",
	"min-rtt-timeout":     "time",
	"max-rtt-timeout":     "time",
	"initial-rtt-timeout": "time",
	"max-retries":         "tries",
	"host-timeout":        "time",
	"script-timeout":      "time",
	"scan-delay":          "time",
	"max-scan-delay":      "time",
	"min-rate":            "rate",
	"max-rate":            "rate",
	"nsock-engine":        "engine",
	"T":                   "template",
	"mtu":                 "value",
	"D":                   "decoys",
	"S":                   "address",
	"e":                   "interface",
	"g":                   "port",
	"source-port":         "port",
	"data":                "hex string",
	"data-string":         "string",
	"data-length":         "number",
	"ip-options":          "options",
	"ttl":                 "value",
	"spoof-mac":           "address|prefix|vendor",
	"proxies":             "urls",
	"scanflags":           "flags",
	"oN":                  "file",
	"oX":                  "file",
	"oS":                  "file",
	"oG":                  "file",
	"oA":                  "basename",
	"stats-every":         "time",
	"resume":              "file",
	"stylesheet":          "path|URL",
	"datadir":             "directory",
	"servicedb":           "file",
	"versiondb":           "file",
}

// parse parses the captured nmap help text and man page. The help page
// supplies the usage line; the man page supplies detailed options and prose.
func parse(helpText, manText string) (doc, error) {
	var d doc
	lines := strings.Split(helpText, "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "Usage:") {
			synopsis := collapseSpaces(strings.TrimSpace(strings.TrimPrefix(line, "Usage:")))
			if synopsis != "" {
				d.synopsis = synopsis
				d.usage = []string{synopsis}
				break
			}
		}
	}
	if d.synopsis == "" {
		return doc{}, errors.New("nmap: help.json is missing a Usage line")
	}
	d.description = sectionParagraph(manText, "DESCRIPTION")
	d.flags = parseManFlags(manText)
	if len(d.flags) == 0 {
		return doc{}, errors.New("nmap: man.txt contains no option headings")
	}
	d.args = []spellbook.Arg{{
		Name:        "target",
		Type:        "target specification",
		Required:    true,
		Variadic:    true,
		Description: "Target host specification: hostname, IP address, network, or address range",
	}}
	return d, nil
}

// sectionParagraph extracts the first paragraph under a top-level man heading.
func sectionParagraph(manText, heading string) string {
	lines := strings.Split(manText, "\n")
	start := -1
	for i, line := range lines {
		if indentOf(line) == 0 && strings.TrimSpace(line) == heading {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return ""
	}
	var parts []string
	started := false
	for _, raw := range lines[start:] {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			if started {
				break
			}
			continue
		}
		if indentOf(raw) == 0 {
			break
		}
		started = true
		parts = append(parts, trimmed)
	}
	return collapseSpaces(strings.Join(parts, " "))
}

// parseManFlags walks the detailed option headings of the nmap man page.
func parseManFlags(manText string) []spellbook.Flag {
	lines := strings.Split(manText, "\n")
	start := 0
	for i, line := range lines {
		if indentOf(line) == 0 && strings.TrimSpace(line) == "OPTIONS SUMMARY" {
			start = i + 1
			break
		}
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if indentOf(lines[i]) == 0 && strings.TrimSpace(lines[i]) == "EXAMPLES" {
			end = i
			break
		}
	}

	var flags []spellbook.Flag
	seen := make(map[string]bool)
	for i := start; i < end; {
		line := lines[i]
		if indentOf(line) != 7 || !strings.HasPrefix(strings.TrimSpace(line), "-") {
			i++
			continue
		}
		heading := strings.TrimSpace(line)
		j := i + 1
		for j < end && indentOf(lines[j]) == 7 && !strings.HasPrefix(strings.TrimSpace(lines[j]), "-") {
			heading += " " + strings.TrimSpace(lines[j])
			j++
		}
		var para []string
		for j < end {
			raw := lines[j]
			trimmed := strings.TrimSpace(raw)
			if trimmed != "" && indentOf(raw) == 0 {
				break
			}
			if indentOf(raw) == 7 && strings.HasPrefix(trimmed, "-") {
				break
			}
			if trimmed != "" {
				para = append(para, trimmed)
			}
			j++
		}
		blockDesc := collapseSpaces(strings.Join(para, " "))
		specs := parseHeading(heading)
		specs = combineAliasPair(specs)
		for _, spec := range specs {
			if spec.name == "" || seen[spec.name] {
				continue
			}
			desc := blockDesc
			if desc == "" {
				desc = spec.inline
			}
			if desc == "" {
				desc = "Nmap command line option."
			}
			flag := spellbook.Flag{
				Name:        spec.name,
				Short:       spec.short,
				Type:        flagType(spec.name, spec.placeholder),
				Description: truncateText(desc, maxExplanation),
				SingleDash:  spec.singleDash,
			}
			seen[spec.name] = true
			flags = append(flags, flag)
		}
		i = j
	}
	return flags
}

// parseHeading splits one man page option heading into option specs and their
// inline parenthetical descriptions.
func parseHeading(heading string) []headingSpec {
	var specs []headingSpec
	for _, clause := range splitHeadingClauses(heading) {
		m := optionRe.FindStringSubmatch(clause)
		if m == nil {
			continue
		}
		rest := m[3]
		inline := ""
		if idx := strings.Index(rest, "("); idx >= 0 {
			inner := rest[idx+1:]
			if end := strings.LastIndex(inner, ")"); end >= 0 {
				inner = inner[:end]
			}
			inline = collapseSpaces(inner)
			rest = rest[:idx]
		}
		placeholder := collapseSpaces(rest)
		specs = append(specs, headingSpec{
			name:        m[2],
			singleDash:  m[1] == "-",
			placeholder: placeholder,
			inline:      inline,
		})
	}
	return specs
}

// splitHeadingClauses splits semicolon separated options and commas that are
// followed by another option token, while preserving commas inside
// placeholders such as host lists.
func splitHeadingClauses(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ';' {
			if c := strings.TrimSpace(s[start:i]); c != "" {
				out = append(out, c)
			}
			start = i + 1
			continue
		}
		if s[i] == ',' {
			j := i + 1
			for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
				j++
			}
			if j < len(s) && s[j] == '-' {
				if c := strings.TrimSpace(s[start:i]); c != "" {
					out = append(out, c)
				}
				start = j
				i = j - 1
			}
		}
	}
	if c := strings.TrimSpace(s[start:]); c != "" {
		out = append(out, c)
	}
	return out
}

// combineAliasPair merges a single short option and its long alias when they
// describe the same flag, such as "-h; --help (Print help summary page)".
func combineAliasPair(specs []headingSpec) []headingSpec {
	if len(specs) != 2 {
		return specs
	}
	first, second := specs[0], specs[1]
	if !first.singleDash || len([]rune(first.name)) != 1 || second.singleDash {
		return specs
	}
	if first.inline != "" && second.inline != "" && first.inline != second.inline {
		return specs
	}
	placeholder := second.placeholder
	if placeholder == "" {
		placeholder = first.placeholder
	}
	inline := second.inline
	if inline == "" {
		inline = first.inline
	}
	return []headingSpec{{
		name:        second.name,
		short:       first.name,
		placeholder: placeholder,
		inline:      inline,
	}}
}

// flagType returns the normalized type for a parsed flag.
func flagType(name, placeholder string) string {
	if t, ok := nmapTypes[name]; ok {
		return t
	}
	if placeholder == "" {
		return "bool"
	}
	return placeholderType(placeholder)
}

// placeholderType trims angle brackets and returns a compact placeholder type.
func placeholderType(raw string) string {
	raw = collapseSpaces(raw)
	raw = strings.Trim(raw, "<>")
	if raw == "" {
		return "bool"
	}
	return raw
}

// indentOf returns the number of leading ASCII spaces on a line.
func indentOf(line string) int {
	n := 0
	for n < len(line) && line[n] == ' ' {
		n++
	}
	return n
}

// collapseSpaces trims and collapses all whitespace runs to single spaces.
func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// truncateText shortens s to at most max runes and marks the cut.
func truncateText(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return strings.TrimSpace(string(runes[:max])) + "..."
}
