package tshark

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"spell/internal/spellbook"
)

// maxFlagDescription caps man page option prose included in the spellbook.
const maxFlagDescription = 500

// errMissingRootHelp reports a help.json without the root command entry.
var errMissingRootHelp = errors.New("tshark: help.json is missing the root help text")

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// parsedHelp is the structured form of the captured `tshark -h` output.
type parsedHelp struct {
	synopsis string
	usage    []string
	flags    []spellbook.Flag
}

var (
	// longNameRe matches a long option token at the start of a token.
	longNameRe = regexp.MustCompile(`^--([A-Za-z0-9][A-Za-z0-9.-]*)`)
	// angleRe extracts a placeholder from angle brackets, for example <field>.
	angleRe = regexp.MustCompile(`<([^<>]+)>`)
	// longAliasRe removes long option aliases from a spec.
	longAliasRe = regexp.MustCompile(`--[A-Za-z0-9][A-Za-z0-9.-]*`)
	// shortAliasRe removes standalone short option aliases from a spec.
	shortAliasRe = regexp.MustCompile(`(^|[\s,|])-[A-Za-z0-9]`)
)

// loadOptionalFixture reads an auxiliary fixture when it exists.
func loadOptionalFixture(fixtureDir, name string) (string, error) {
	data, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("tshark: read %s: %w", name, err)
	}
	return string(data), nil
}

// loadExamples reads optional fixtures/examples.json.
func loadExamples(fixtureDir string) (map[string][]spellbook.Example, error) {
	data, err := os.ReadFile(filepath.Join(fixtureDir, "examples.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tshark: read examples.json: %w", err)
	}
	var parsed examplesFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("tshark: parse examples.json: %w", err)
	}
	return parsed.Examples, nil
}

// parseHelp parses the sanitized `tshark -h` help text. Option lines start
// with exactly two spaces and a dash; their descriptions are either inline
// after a two-space gutter or on more deeply indented continuation lines.
func parseHelp(text string) parsedHelp {
	var out parsedHelp
	var current []int
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			current = nil
			continue
		}
		if !strings.HasPrefix(line, " ") && strings.HasPrefix(trimmed, "Usage:") {
			usage := strings.TrimSpace(strings.TrimPrefix(trimmed, "Usage:"))
			if usage != "" {
				out.usage = append(out.usage, usage)
				if out.synopsis == "" {
					out.synopsis = usage
				}
			}
			current = nil
			continue
		}
		if leadingIndent(line) == 2 && strings.HasPrefix(trimmed, "-") {
			spec, desc := splitOptionLine(trimmed)
			flags := flagsFromSpec(spec)
			current = nil
			for _, flag := range flags {
				flag.Description = normalizeText(desc)
				if flag.Description != "" {
					flag.Description = truncateText(flag.Description, maxFlagDescription)
				}
				out.flags = append(out.flags, flag)
				current = append(current, len(out.flags)-1)
			}
			continue
		}
		if len(current) > 0 && leadingIndent(line) > 2 {
			fragment := normalizeText(trimmed)
			if fragment == "" {
				continue
			}
			for _, idx := range current {
				out.flags[idx].Description = joinSpaced(out.flags[idx].Description, fragment)
			}
			continue
		}
		if !strings.HasPrefix(line, " ") {
			current = nil
		}
	}
	for i := range out.flags {
		flag := &out.flags[i]
		flag.Description = truncateText(normalizeText(flag.Description), maxFlagDescription)
		if flag.Type == "" {
			flag.Type = "bool"
		}
	}
	return out
}

// splitOptionLine separates an option specification from an inline
// description. The help layout normally uses two or more spaces as a gutter;
// a few long option specifications use a single space before a lowercase or
// capitalized description, so the scanner falls back to token shapes.
func splitOptionLine(trimmed string) (spec, desc string) {
	if idx := indexDoubleSpace(trimmed); idx >= 0 {
		return strings.TrimSpace(trimmed[:idx]), strings.TrimSpace(trimmed[idx:])
	}
	fields := strings.Fields(trimmed)
	i := 0
	for i < len(fields) {
		token := strings.Trim(fields[i], ",")
		if isOptionToken(token) {
			i++
			continue
		}
		if len(token) > 0 && strings.ContainsRune("<[{(", rune(token[0])) {
			i = placeholderEnd(fields, i)
			continue
		}
		if looksLikePlaceholder(token) {
			i++
			continue
		}
		break
	}
	if i == 0 {
		return trimmed, ""
	}
	return strings.Join(fields[:i], " "), strings.Join(fields[i:], " ")
}

// parseManFlags extracts the documented options from the OPTIONS, DISSECTION
// OPTIONS, and DIAGNOSTIC OPTIONS areas of the tshark(1) man page.
func parseManFlags(text string) []spellbook.Flag {
	lines := strings.Split(text, "\n")
	inOptions := false
	seen := make(map[string]bool)
	var out []spellbook.Flag
	var current []spellbook.Flag
	var descLines []string

	flush := func() {
		if len(current) == 0 {
			return
		}
		desc := truncateText(joinManLines(descLines), maxFlagDescription)
		for _, flag := range current {
			if seen[flag.Name] {
				continue
			}
			flag.Description = desc
			if flag.Type == "" {
				flag.Type = "bool"
			}
			seen[flag.Name] = true
			out = append(out, flag)
		}
		current = nil
		descLines = nil
	}

	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		if line == "OPTIONS" {
			inOptions = true
			continue
		}
		if !inOptions {
			continue
		}
		if line == "CAPTURE FILTER SYNTAX" || line == "FILES" || line == "OUTPUT" || line == "ENVIRONMENT VARIABLES" || line == "SEE ALSO" {
			flush()
			break
		}
		if strings.HasPrefix(line, "       -") {
			flush()
			trimmed := strings.TrimSpace(line)
			fields := strings.Fields(trimmed)
			if len(fields) == 0 {
				continue
			}
			spec := fields[0]
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, spec))
			flags := flagsFromSpec(spec)
			flagType := manHeaderType(rest)
			for i := range flags {
				flags[i].Type = flagType
			}
			current = flags
			continue
		}
		if len(current) == 0 {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if leadingIndent(line) >= 10 {
			descLines = append(descLines, trimmed)
			continue
		}
		flush()
	}
	flush()
	return out
}

// manHeaderType derives a flag value type from the text after the option
// token in a man page option header.
func manHeaderType(rest string) string {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "bool"
	}
	if m := angleRe.FindStringSubmatch(rest); m != nil {
		return truncateText(normalizeText(m[1]), 80)
	}
	return truncateText(normalizeText(rest), 80)
}

// parseManDescription returns the first paragraph of the DESCRIPTION section
// of the tshark(1) man page.
func parseManDescription(text string) string {
	lines := strings.Split(text, "\n")
	found := false
	var para []string
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if !found {
			if raw == "DESCRIPTION" {
				found = true
			}
			continue
		}
		if trimmed == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		if !strings.HasPrefix(raw, " ") {
			break
		}
		para = append(para, raw)
	}
	return joinManLines(para)
}

// mergeFlags keeps the captured help entries first and appends man page
// options that the short help omits. Help descriptions win for shared flags.
func mergeFlags(helpFlags, manFlags []spellbook.Flag) []spellbook.Flag {
	out := make([]spellbook.Flag, 0, len(helpFlags)+len(manFlags))
	index := make(map[string]int, len(helpFlags)+len(manFlags))
	for _, flag := range helpFlags {
		if flag.Name == "" {
			continue
		}
		if idx, ok := index[flag.Name]; ok {
			if out[idx].Description == "" && flag.Description != "" {
				out[idx].Description = flag.Description
			}
			if out[idx].Short == "" && flag.Short != "" {
				out[idx].Short = flag.Short
			}
			continue
		}
		if flag.Short == "" && len([]rune(flag.Name)) == 1 {
			matched := false
			for i := range out {
				if out[i].Short != flag.Name {
					continue
				}
				if out[i].Description == "" && flag.Description != "" {
					out[i].Description = flag.Description
				}
				matched = true
				break
			}
			if matched {
				continue
			}
		}
		index[flag.Name] = len(out)
		out = append(out, flag)
	}
	for _, flag := range manFlags {
		if flag.Name == "" {
			continue
		}
		if idx, ok := index[flag.Name]; ok {
			if out[idx].Short == "" && flag.Short != "" {
				out[idx].Short = flag.Short
			}
			if (out[idx].Type == "" || out[idx].Type == "bool") && flag.Type != "" && flag.Type != "bool" {
				out[idx].Type = flag.Type
			}
			if out[idx].Description == "" && flag.Description != "" {
				out[idx].Description = flag.Description
			}
			continue
		}
		index[flag.Name] = len(out)
		out = append(out, flag)
	}
	return out
}

// flagsFromSpec parses one option specification into spellbook flags. Short
// and long aliases on the same line become one flag; multiple long aliases
// share the short alias when only one is present.
func flagsFromSpec(spec string) []spellbook.Flag {
	parts := strings.FieldsFunc(spec, func(r rune) bool {
		return r == ',' || r == '|' || unicode.IsSpace(r)
	})
	var longs []string
	var shorts []string
	seenLong := make(map[string]bool)
	seenShort := make(map[string]bool)
	for _, raw := range parts {
		token := strings.TrimSpace(raw)
		if token == "" {
			continue
		}
		if strings.HasPrefix(token, "--") {
			if m := longNameRe.FindStringSubmatch(token); m != nil && !seenLong[m[1]] {
				seenLong[m[1]] = true
				longs = append(longs, m[1])
			}
			continue
		}
		if strings.HasPrefix(token, "-") && len(token) > 1 {
			if isAlphaNum(rune(token[1])) && !seenShort[token[1:2]] {
				seenShort[token[1:2]] = true
				shorts = append(shorts, token[1:2])
			}
		}
	}
	flagType := flagTypeFromSpec(spec)
	var out []spellbook.Flag
	if len(longs) > 0 {
		for i, name := range longs {
			flag := spellbook.Flag{Name: name, Type: flagType}
			if i == 0 && len(shorts) == 1 {
				flag.Short = shorts[0]
			}
			out = append(out, flag)
		}
		return out
	}
	for _, short := range shorts {
		out = append(out, spellbook.Flag{Name: short, Type: flagType})
	}
	return out
}

// flagTypeFromSpec derives the value type or placeholder from an option
// specification. Boolean options without a value placeholder use "bool".
func flagTypeFromSpec(spec string) string {
	if m := angleRe.FindStringSubmatch(spec); m != nil {
		return truncateText(normalizeText(m[1]), 80)
	}
	left := longAliasRe.ReplaceAllString(spec, " ")
	left = shortAliasRe.ReplaceAllString(left, "$1")
	left = strings.TrimSpace(normalizeText(left))
	left = strings.Trim(left, ",|")
	left = strings.TrimSpace(left)
	if left == "" {
		return "bool"
	}
	if strings.HasPrefix(left, "[") && strings.HasSuffix(left, "]") {
		left = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(left, "["), "]"))
	}
	if left == "" {
		return "bool"
	}
	return truncateText(left, 80)
}

// joinManLines unwraps indented man page prose and joins it into one line.
// Lowercase continuation fragments after a hyphen are folded into the word;
// option names split after a dash keep their hyphen.
func joinManLines(lines []string) string {
	out := ""
	for _, raw := range lines {
		part := normalizeText(raw)
		if part == "" {
			continue
		}
		if out == "" {
			out = part
			continue
		}
		if strings.HasSuffix(out, "-") && len(part) > 0 && part[0] >= 'a' && part[0] <= 'z' {
			word := out
			if idx := strings.LastIndex(out, " "); idx >= 0 {
				word = out[idx+1:]
			}
			if strings.HasPrefix(word, "-") {
				out += part
			} else {
				out = strings.TrimSuffix(out, "-") + part
			}
			continue
		}
		out += " " + part
	}
	return out
}

// normalizeText trims and collapses all whitespace runs to single spaces.
func normalizeText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// joinSpaced joins two normalized fragments with one space.
func joinSpaced(a, b string) string {
	a = normalizeText(a)
	b = normalizeText(b)
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " " + b
}

// truncateText shortens s to at most max runes at a word boundary when
// possible and marks the cut with an ellipsis.
func truncateText(s string, max int) string {
	s = normalizeText(s)
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	cut := string(runes[:max])
	if idx := strings.LastIndex(cut, " "); idx > max/2 {
		cut = cut[:idx]
	}
	return strings.TrimSpace(cut) + "..."
}

// indexDoubleSpace returns the index of the first two-space gutter.
func indexDoubleSpace(s string) int {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == ' ' && s[i+1] == ' ' {
			return i
		}
	}
	return -1
}

// leadingIndent returns the number of leading space characters on a line.
func leadingIndent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

// placeholderEnd returns the index after a bracketed placeholder that may
// span spaces within a help line, such as <autostop condition>.
func placeholderEnd(fields []string, start int) int {
	open := fields[start][0]
	close := byte('>')
	switch open {
	case '[':
		close = ']'
	case '{':
		close = '}'
	case '(':
		close = ')'
	}
	if strings.IndexByte(fields[start], close) >= 0 {
		return start + 1
	}
	for i := start + 1; i < len(fields); i++ {
		if strings.IndexByte(fields[i], close) >= 0 {
			return i + 1
		}
	}
	return start + 1
}

// isOptionToken reports whether token starts with one or two dashes and a
// following option character.
func isOptionToken(token string) bool {
	if !strings.HasPrefix(token, "-") || len(token) < 2 {
		return false
	}
	return token[1] == '-' || isAlphaNum(rune(token[1]))
}

// looksLikePlaceholder reports whether a help token documents a value rather
// than prose. Angle brackets, alternations, ellipses, and attached equals
// signs all occur in the captured help syntax.
func looksLikePlaceholder(token string) bool {
	if token == "" {
		return false
	}
	switch token[0] {
	case '<', '[', '{', '(':
		return true
	}
	if strings.ContainsAny(token, "|=") || strings.Contains(token, "...") {
		return true
	}
	if isAllUpperToken(token) {
		return true
	}
	return false
}

// isAllUpperToken reports whether a token is an uppercase placeholder such as
// VALUE or FILE, excluding ordinary capitalized words.
func isAllUpperToken(token string) bool {
	hasLetter := false
	for _, r := range token {
		if r >= 'a' && r <= 'z' {
			return false
		}
		if r >= 'A' && r <= 'Z' {
			hasLetter = true
			continue
		}
		if r >= '0' && r <= '9' {
			continue
		}
		if r == '-' || r == '_' || r == '[' || r == ']' || r == ',' {
			continue
		}
		return false
	}
	return hasLetter
}

// isAlphaNum reports whether r is an ASCII letter or digit.
func isAlphaNum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}
