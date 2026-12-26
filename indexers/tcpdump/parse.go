package tcpdump

import (
	"errors"
	"regexp"
	"strings"

	"spell/internal/spellbook"
)

// doc is the parsed form of the captured tcpdump help and man page fixtures.
type doc struct {
	synopsis    string
	usage       []string
	description string
	flags       []spellbook.Flag
	args        []spellbook.Arg
}

// headingItem is one option heading parsed from the tcpdump man page.
type headingItem struct {
	name        string
	singleDash  bool
	placeholder string
	inline      string
}

// optionRe matches an option at the start of a tcpdump man page heading.
var optionRe = regexp.MustCompile(`^(-{1,2})([A-Za-z0-9#][A-Za-z0-9-]*)(.*)$`)

// tcpdumpTypes maps canonical option names to concise value types.
var tcpdumpTypes = map[string]string{
	"buffer-size":           "buffer_size",
	"interface":             "interface",
	"time-stamp-type":       "tstamp_type",
	"time-stamp-precision":  "tstamp_precision",
	"direction":             "direction",
	"snapshot-length":       "snaplen",
	"linktype":              "datalinktype",
	"relinquish-privileges": "user",
	"B":                     "buffer_size",
	"c":                     "count",
	"C":                     "file_size",
	"E":                     "spi@ipaddr algo:secret",
	"F":                     "file",
	"G":                     "rotate_seconds",
	"i":                     "interface",
	"j":                     "tstamp_type",
	"m":                     "module",
	"M":                     "secret",
	"Q":                     "direction",
	"r":                     "file",
	"s":                     "snaplen",
	"T":                     "type",
	"V":                     "file",
	"w":                     "file",
	"W":                     "filecount",
	"y":                     "datalinktype",
	"z":                     "postrotate-command",
	"Z":                     "user",
}

// parse parses the captured tcpdump help text and man page. The help page
// supplies the usage line; the man page supplies detailed options and prose.
func parse(helpText, manText string) (doc, error) {
	var d doc
	usage, ok := parseUsage(helpText)
	if !ok {
		return doc{}, errors.New("tcpdump: help.json is missing a Usage line")
	}
	d.synopsis = usage
	d.usage = []string{usage}
	d.description = sectionParagraph(manText, "DESCRIPTION")
	d.flags = parseManFlags(manText)
	if len(d.flags) == 0 {
		return doc{}, errors.New("tcpdump: man.txt contains no option headings")
	}
	d.args = []spellbook.Arg{{
		Name:        "expression",
		Type:        "pcap-filter",
		Required:    false,
		Variadic:    true,
		Description: "Packet filter expression (see pcap-filter(7)); if omitted, all packets are dumped",
	}}
	return d, nil
}

// parseUsage joins the wrapped tcpdump help usage lines into one line.
func parseUsage(helpText string) (string, bool) {
	lines := strings.Split(helpText, "\n")
	start := -1
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "Usage:") {
			start = i
			break
		}
	}
	if start < 0 {
		return "", false
	}
	first := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[start]), "Usage:"))
	parts := []string{first}
	for i := start + 1; i < len(lines); i++ {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			break
		}
		if raw[0] != ' ' && raw[0] != '\t' {
			break
		}
		parts = append(parts, trimmed)
	}
	usage := collapseSpaces(strings.Join(parts, " "))
	if usage == "" {
		return "", false
	}
	return usage, true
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

// parseManFlags walks the OPTIONS section of the tcpdump man page.
func parseManFlags(manText string) []spellbook.Flag {
	lines := strings.Split(manText, "\n")
	start := -1
	for i, line := range lines {
		if indentOf(line) == 0 && strings.TrimSpace(line) == "OPTIONS" {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return nil
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if indentOf(lines[i]) == 0 && strings.TrimSpace(lines[i]) != "" {
			end = i
			break
		}
	}

	var flags []spellbook.Flag
	seen := make(map[string]bool)
	for i := start; i < end; {
		if !isOptionHeading(lines[i]) {
			i++
			continue
		}
		var items []headingItem
		for i < end && isOptionHeading(lines[i]) {
			items = append(items, parseHeadingItem(lines[i]))
			i++
		}
		var descParts []string
		for _, item := range items {
			if item.inline != "" {
				descParts = append(descParts, item.inline)
			}
		}
		for i < end && !isOptionHeading(lines[i]) {
			if trimmed := strings.TrimSpace(lines[i]); trimmed != "" {
				descParts = append(descParts, trimmed)
			}
			i++
		}
		desc := collapseSpaces(strings.Join(descParts, " "))
		for _, flag := range buildFlags(items, desc) {
			if flag.Name == "" || seen[flag.Name] {
				continue
			}
			seen[flag.Name] = true
			flags = append(flags, flag)
		}
	}
	return flags
}

// isOptionHeading reports whether a line is a man page option heading at the
// standard seven-space indent.
func isOptionHeading(line string) bool {
	return indentOf(line) == 7 && strings.HasPrefix(strings.TrimSpace(line), "-")
}

// parseHeadingItem parses one option heading line into its name, placeholder,
// and any inline description.
func parseHeadingItem(line string) headingItem {
	trimmed := strings.TrimSpace(line)
	m := optionRe.FindStringSubmatch(trimmed)
	if m == nil {
		return headingItem{}
	}
	item := headingItem{name: m[2], singleDash: m[1] == "-"}
	rest := m[3]
	if rest == "" {
		return item
	}
	if strings.HasPrefix(rest, "=") {
		value := rest[1:]
		if idx := strings.IndexAny(value, " \t"); idx >= 0 {
			item.placeholder = collapseSpaces(value[:idx])
			item.inline = collapseSpaces(value[idx:])
		} else {
			item.placeholder = collapseSpaces(value)
		}
		return item
	}
	lead := 0
	for lead < len(rest) && (rest[lead] == ' ' || rest[lead] == '\t') {
		lead++
	}
	body := strings.TrimSpace(rest)
	if body == "" {
		return item
	}
	if lead >= 2 || strings.ContainsAny(body, " \t") {
		item.inline = collapseSpaces(body)
		return item
	}
	item.placeholder = collapseSpaces(body)
	return item
}

// buildFlags converts one heading block into flags. A single-dash short option
// followed by a double-dash long option on consecutive heading lines forms one
// flag with a short alias; other consecutive headings are distinct flags that
// share the block description.
func buildFlags(items []headingItem, desc string) []spellbook.Flag {
	if len(items) == 0 {
		return nil
	}
	if len(items) == 2 && items[0].singleDash && len([]rune(items[0].name)) == 1 && !items[1].singleDash {
		placeholder := items[1].placeholder
		if placeholder == "" {
			placeholder = items[0].placeholder
		}
		return []spellbook.Flag{{
			Name:        items[1].name,
			Short:       items[0].name,
			Type:        flagType(items[1].name, placeholder),
			Description: desc,
		}}
	}
	flags := make([]spellbook.Flag, 0, len(items))
	for _, item := range items {
		if item.name == "" {
			continue
		}
		flags = append(flags, spellbook.Flag{
			Name:        item.name,
			Type:        flagType(item.name, item.placeholder),
			Description: desc,
			SingleDash:  item.singleDash,
		})
	}
	return flags
}

// flagType returns the normalized type for a parsed tcpdump flag.
func flagType(name, placeholder string) string {
	if t, ok := tcpdumpTypes[name]; ok {
		return t
	}
	if placeholder != "" {
		return placeholder
	}
	return "bool"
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
