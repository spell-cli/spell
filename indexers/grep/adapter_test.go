package grep

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"spell/internal/spellbook"
)

// indexFixtures runs Index once and fails the test on any error.
func indexFixtures(t *testing.T) spellbook.Result {
	t.Helper()
	result, err := New().Index(context.Background(), "fixtures")
	if err != nil {
		t.Fatalf("Index: %v", err)
	}
	if len(result.Entries) == 0 {
		t.Fatal("Index returned no entries")
	}
	return result
}

// assertASCII fails the test when text contains non-ASCII or control runes.
func assertASCII(t *testing.T, what, text string) {
	t.Helper()
	for _, r := range text {
		if r > 127 || (r < 32 && r != '\n') {
			t.Fatalf("%s contains non-ASCII rune %q in %q", what, r, text)
		}
	}
}

// hasFlag reports whether the entry defines the named flag.
func hasFlag(entry spellbook.Entry, name string) (spellbook.Flag, bool) {
	for _, flag := range entry.Flags {
		if flag.Name == name {
			return flag, true
		}
	}
	return spellbook.Flag{}, false
}

// argOf returns the named positional argument.
func argOf(entry spellbook.Entry, name string) (spellbook.Arg, bool) {
	for _, arg := range entry.Args {
		if arg.Name == name {
			return arg, true
		}
	}
	return spellbook.Arg{}, false
}

func TestIndexValidAndDeterministic(t *testing.T) {
	result := indexFixtures(t)
	if result.Tool.ID != "grep" || result.Tool.Name != "grep" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "3.11" {
		t.Fatalf("version = %q, want 3.11", result.Tool.Version)
	}
	if result.Tool.SourceKind != "help" {
		t.Fatalf("source kind = %q, want help", result.Tool.SourceKind)
	}
	if !strings.Contains(result.Tool.SourceRef, "3.11") || !strings.Contains(result.Tool.SourceRef, "err0r") {
		t.Fatalf("source ref = %q", result.Tool.SourceRef)
	}
	if result.Tool.Summary == "" || result.Tool.AdapterVersion == "" {
		t.Fatalf("incomplete tool metadata: %+v", result.Tool)
	}
	if len(result.Entries) != 1 {
		t.Fatalf("entry count = %d, want 1", len(result.Entries))
	}
	entry := result.Entries[0]
	if err := entry.Validate(); err != nil {
		t.Fatalf("entry %q: %v", entry.ID, err)
	}
	if entry.ID != "grep" || entry.Tool != "grep" || len(entry.Path) != 0 {
		t.Fatalf("root entry identity wrong: %+v", entry)
	}
	if entry.Summary != "Search for PATTERNS in each FILE" {
		t.Fatalf("summary = %q", entry.Summary)
	}
	if entry.Synopsis != "grep [OPTION]... PATTERNS [FILE]..." {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	if len(entry.Usage) != 1 || entry.Usage[0] != entry.Synopsis {
		t.Fatalf("usage = %v", entry.Usage)
	}
	if !strings.Contains(entry.Explanation, "Search for PATTERNS in each FILE.") {
		t.Fatalf("explanation = %q", entry.Explanation)
	}
	if !strings.Contains(entry.Explanation, "Exit status") {
		t.Fatalf("explanation missing footer prose: %q", entry.Explanation)
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
	}

	assertASCII(t, "summary", entry.Summary)
	assertASCII(t, "explanation", entry.Explanation)
	assertASCII(t, "intent", entry.Intent)
	assertASCII(t, "synopsis", entry.Synopsis)
	for _, usage := range entry.Usage {
		assertASCII(t, "usage", usage)
	}
	for _, flag := range entry.Flags {
		assertASCII(t, "flag "+flag.Name, flag.Description)
		assertASCII(t, "flag type "+flag.Name, flag.Type)
	}
	for _, arg := range entry.Args {
		assertASCII(t, "arg "+arg.Name, arg.Description)
	}
	for _, example := range entry.Examples {
		assertASCII(t, "example", example.Command)
		assertASCII(t, "example description", example.Description)
	}

	first, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(indexFixtures(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("Index output is not deterministic")
	}
}

func TestRepresentativeFlagsAndArgs(t *testing.T) {
	entry := indexFixtures(t).Entries[0]
	if len(entry.Flags) != 50 {
		t.Fatalf("flag count = %d, want 50", len(entry.Flags))
	}
	for _, want := range []string{"grep", "search", "pattern", "regex", "lines", "text", "files", "recursive"} {
		if !strings.Contains(" "+entry.Intent+" ", " "+want+" ") {
			t.Fatalf("intent %q missing %q", entry.Intent, want)
		}
	}

	checks := []struct {
		name  string
		short string
		typ   string
		oneD  bool
	}{
		{name: "extended-regexp", short: "E", typ: "bool"},
		{name: "fixed-strings", short: "F", typ: "bool"},
		{name: "regexp", short: "e", typ: "PATTERNS"},
		{name: "file", short: "f", typ: "FILE"},
		{name: "ignore-case", short: "i", typ: "bool"},
		{name: "no-ignore-case", typ: "bool"},
		{name: "max-count", short: "m", typ: "NUM"},
		{name: "quiet", short: "q", typ: "bool"},
		{name: "silent", typ: "bool"},
		{name: "color", typ: "WHEN"},
		{name: "colour", typ: "WHEN"},
		{name: "recursive", short: "r", typ: "bool"},
		{name: "exclude-from", typ: "FILE"},
		{name: "version", short: "V", typ: "bool"},
		{name: "help", typ: "bool"},
		{name: "I", typ: "bool", oneD: true},
		{name: "NUM", typ: "int", oneD: true},
	}
	for _, want := range checks {
		flag, ok := hasFlag(entry, want.name)
		if !ok {
			t.Fatalf("flag %q missing", want.name)
		}
		if flag.Short != want.short {
			t.Errorf("flag %q short = %q, want %q", want.name, flag.Short, want.short)
		}
		if flag.Type != want.typ {
			t.Errorf("flag %q type = %q, want %q", want.name, flag.Type, want.typ)
		}
		if flag.SingleDash != want.oneD {
			t.Errorf("flag %q single dash = %v, want %v", want.name, flag.SingleDash, want.oneD)
		}
		if flag.Description == "" {
			t.Errorf("flag %q has empty description", want.name)
		}
	}
	quiet, _ := hasFlag(entry, "quiet")
	if quiet.Description != "suppress all normal output" {
		t.Errorf("quiet description = %q", quiet.Description)
	}
	color, _ := hasFlag(entry, "color")
	if !strings.Contains(color.Description, "use markers to highlight the matching strings") ||
		!strings.Contains(color.Description, "WHEN is 'always', 'never', or 'auto'") {
		t.Errorf("color description = %q", color.Description)
	}
	help, _ := hasFlag(entry, "help")
	if help.Description != "display this help text and exit" {
		t.Errorf("help description = %q", help.Description)
	}

	patterns, ok := argOf(entry, "PATTERNS")
	if !ok || !patterns.Required || patterns.Variadic {
		t.Fatalf("PATTERNS arg wrong: %+v", patterns)
	}
	file, ok := argOf(entry, "FILE")
	if !ok || file.Required || !file.Variadic {
		t.Fatalf("FILE arg wrong: %+v", file)
	}
	if len(entry.Args) != 2 {
		t.Fatalf("args = %+v", entry.Args)
	}

	if len(entry.Examples) != 1 || entry.Examples[0].Command != "grep -i 'hello world' menu.h main.c" {
		t.Fatalf("examples = %+v", entry.Examples)
	}
}

func TestID(t *testing.T) {
	if got := New().ID(); got != "grep" {
		t.Errorf("New().ID() = %q, want grep", got)
	}
	if got := ID(); got != "grep" {
		t.Errorf("ID() = %q, want grep", got)
	}
}
