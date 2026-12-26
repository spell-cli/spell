package gpg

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

// examplesFile mirrors the optional fixtures/examples.json file.
type examplesFile struct {
	Examples map[string][]spellbook.Example `json:"examples"`
}

// parsedHelp is the structured form of the captured `gpg --help` output.
type parsedHelp struct {
	synopsis string
	usage    []string
	flags    []spellbook.Flag
}

var (
	// longNameRe matches a long option token at the start of a token.
	longNameRe = regexp.MustCompile(`^--([A-Za-z0-9][A-Za-z0-9.-]*)`)
	// angleRe extracts a placeholder from angle brackets, for example <file>.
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
		return "", fmt.Errorf("gpg: read %s: %w", name, err)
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
		return nil, fmt.Errorf("gpg: read examples.json: %w", err)
	}
	var parsed examplesFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("gpg: parse examples.json: %w", err)
	}
	return parsed.Examples, nil
}

// parseHelp parses the sanitized `gpg --help` output. It reads the Syntax line
// for usage and the command/option sections up to Examples.
func parseHelp(text string) parsedHelp {
	var out parsedHelp
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Syntax:") {
			usage := strings.TrimSpace(strings.TrimPrefix(trimmed, "Syntax:"))
			if usage != "" {
				out.usage = append(out.usage, usage)
				if out.synopsis == "" {
					out.synopsis = usage
				}
			}
			continue
		}
		if trimmed == "Examples:" || strings.HasPrefix(trimmed, "(See the man page") {
			break
		}
		if trimmed == "" || !strings.HasPrefix(trimmed, "-") || !strings.HasPrefix(line, " ") {
			continue
		}
		spec, desc := splitOptionLine(trimmed)
		for _, flag := range flagsFromSpec(spec) {
			flag.Description = truncateText(normalizeText(desc), maxFlagDescription)
			if flag.Description == "" {
				continue
			}
			out.flags = append(out.flags, flag)
		}
	}
	return out
}

// parseManFlags extracts documented commands and options from the COMMANDS
// and OPTIONS sections of the gpg(1) man page. Consecutive option header
// lines before a description are treated as aliases of the same logical
// option; a single short alias is folded into the first long option.
func parseManFlags(text string) []spellbook.Flag {
	lines := strings.Split(text, "\n")
	active := false
	var pending []spellbook.Flag
	var descInitial string
	var descLines []string
	hasText := false
	out := make([]spellbook.Flag, 0)
	index := make(map[string]int)

	flush := func() {
		if len(pending) == 0 {
			return
		}
		desc := truncateText(joinManLines(append([]string{descInitial}, descLines...)), maxFlagDescription)
		var longs []int
		var shorts []int
		for i, flag := range pending {
			if isShortOnly(flag) {
				shorts = append(shorts, i)
			} else {
				longs = append(longs, i)
			}
		}
		usedShort := make(map[int]bool)
		if len(longs) > 0 && len(shorts) > 0 && pending[longs[0]].Short == "" {
			pending[longs[0]].Short = pending[shorts[0]].Name
			usedShort[shorts[0]] = true
		}
		for i, flag := range pending {
			if usedShort[i] || (isShortOnly(flag) && len(longs) > 0) {
				continue
			}
			if desc != "" {
				flag.Description = desc
			}
			if flag.Description == "" {
				continue
			}
			if idx, ok := index[flag.Name]; ok {
				existing := &out[idx]
				if existing.Short == "" && flag.Short != "" {
					existing.Short = flag.Short
				}
				if existing.Description == "" && flag.Description != "" {
					existing.Description = flag.Description
				}
				if (existing.Type == "" || existing.Type == "bool") && flag.Type != "" && flag.Type != "bool" {
					existing.Type = flag.Type
				}
				continue
			}
			index[flag.Name] = len(out)
			out = append(out, flag)
		}
		pending = nil
		descInitial = ""
		descLines = nil
		hasText = false
	}

	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		if line == "COMMANDS" {
			active = true
			continue
		}
		if !active {
			continue
		}
		if line == "EXAMPLES" {
			flush()
			break
		}
		if strings.HasPrefix(line, "       -") {
			spec, inline := splitManHeader(line[7:])
			flags := flagsFromSpec(spec)
			if len(flags) == 0 {
				continue
			}
			if len(pending) > 0 && hasText {
				flush()
			}
			if len(pending) == 0 {
				descInitial = ""
				descLines = nil
				hasText = false
			}
			pending = append(pending, flags...)
			if inline != "" {
				descInitial = normalizeText(inline)
				hasText = true
			}
			continue
		}
		if len(pending) == 0 {
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if leadingIndent(line) >= 10 {
			descLines = append(descLines, trimmed)
			hasText = true
			continue
		}
		flush()
	}
	flush()
	return out
}

// splitManHeader separates a man page option header into its option
// specification and any inline description. Man page headers use a two-space
// gutter when a description starts on the same line; a few entries (--pgp6,
// --pgp7, --pgp8) separate the option from an uppercase prose description
// with a single space.
func splitManHeader(header string) (spec, inline string) {
	s := strings.TrimSpace(header)
	if idx := indexDoubleSpace(s); idx >= 0 {
		return strings.TrimSpace(s[:idx]), strings.TrimSpace(s[idx:])
	}
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return "", ""
	}
	first := fields[0]
	rest := strings.TrimSpace(strings.TrimPrefix(s, first))
	if rest != "" && (rest[0] >= 'A' && rest[0] <= 'Z' || rest[0] == '`' || rest[0] == '"') {
		return first, rest
	}
	return s, ""
}

// mergeFlags merges help flags into the man page flag list. Help descriptions
// are concise and win for shared flags; help-only flags such as --server are
// appended after the man page options.
func mergeFlags(manFlags, helpFlags []spellbook.Flag) []spellbook.Flag {
	out := make([]spellbook.Flag, 0, len(manFlags)+len(helpFlags))
	index := make(map[string]int, len(manFlags)+len(helpFlags))
	for _, flag := range manFlags {
		if flag.Name == "" {
			continue
		}
		index[flag.Name] = len(out)
		out = append(out, flag)
	}
	for _, flag := range helpFlags {
		if flag.Name == "" {
			continue
		}
		if idx, ok := index[flag.Name]; ok {
			existing := &out[idx]
			if flag.Description != "" {
				existing.Description = flag.Description
			}
			if existing.Short == "" && flag.Short != "" {
				existing.Short = flag.Short
			}
			if (existing.Type == "" || existing.Type == "bool") && flag.Type != "" && flag.Type != "bool" {
				existing.Type = flag.Type
			}
			continue
		}
		if flag.Short == "" && len([]rune(flag.Name)) == 1 {
			matched := false
			for i := range out {
				if out[i].Short != flag.Name {
					continue
				}
				if flag.Description != "" {
					out[i].Description = flag.Description
				}
				if (out[i].Type == "" || out[i].Type == "bool") && flag.Type != "" && flag.Type != "bool" {
					out[i].Type = flag.Type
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
	return out
}

// parseManDescription returns the first paragraph of the DESCRIPTION section
// of the gpg(1) man page.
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

// flagsFromSpec parses one option specification into spellbook flags.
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
// specification. Options without a value placeholder use "bool".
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
	if (strings.HasPrefix(left, "[") && strings.HasSuffix(left, "]")) ||
		(strings.HasPrefix(left, "{") && strings.HasSuffix(left, "}")) {
		left = strings.TrimSpace(left[1 : len(left)-1])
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

// splitOptionLine separates an option specification from an inline
// description using the two-space gutter, with a token-shape fallback.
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

// placeholderEnd returns the index after a bracketed placeholder that may
// span spaces within a help line, such as <capture interface>.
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

// isShortOnly reports whether a flag carries a single-character name with no
// separate short alias field.
func isShortOnly(flag spellbook.Flag) bool {
	return len([]rune(flag.Name)) == 1 && flag.Short == ""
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
// than prose.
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
	return isAllUpperToken(token)
}

// isAllUpperToken reports whether a token is an uppercase placeholder such as
// VALUE, FILE, or USER-ID.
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
