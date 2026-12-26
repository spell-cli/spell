package sed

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
	if result.Tool.ID != "sed" || result.Tool.Name != "sed" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "4.9" {
		t.Fatalf("version = %q, want 4.9", result.Tool.Version)
	}
	if result.Tool.SourceKind != "help" {
		t.Fatalf("source kind = %q, want help", result.Tool.SourceKind)
	}
	if !strings.Contains(result.Tool.SourceRef, "4.9") || !strings.Contains(result.Tool.SourceRef, "err0r") {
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
	if entry.ID != "sed" || entry.Tool != "sed" || len(entry.Path) != 0 {
		t.Fatalf("root entry identity wrong: %+v", entry)
	}
	if entry.Summary != "Stream editor for filtering and transforming text" {
		t.Fatalf("summary = %q", entry.Summary)
	}
	if entry.Synopsis != "sed [OPTION]... {script-only-if-no-other-script} [input-file]..." {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	if len(entry.Usage) != 1 || entry.Usage[0] != entry.Synopsis {
		t.Fatalf("usage = %v", entry.Usage)
	}
	if !strings.Contains(entry.Explanation, "If no -e, --expression, -f, or --file option is given") {
		t.Fatalf("explanation = %q", entry.Explanation)
	}
	if !strings.Contains(entry.Explanation, "standard input is read") {
		t.Fatalf("explanation missing standard input note: %q", entry.Explanation)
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
	if len(entry.Flags) != 17 {
		t.Fatalf("flag count = %d, want 17", len(entry.Flags))
	}
	for _, want := range []string{"sed", "replace", "edit", "stream", "regex"} {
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
		{name: "quiet", short: "n", typ: "bool"},
		{name: "silent", typ: "bool"},
		{name: "debug", typ: "bool"},
		{name: "expression", short: "e", typ: "script"},
		{name: "file", short: "f", typ: "script-file"},
		{name: "follow-symlinks", typ: "bool"},
		{name: "in-place", short: "i", typ: "SUFFIX"},
		{name: "line-length", short: "l", typ: "N"},
		{name: "posix", typ: "bool"},
		{name: "regexp-extended", short: "E", typ: "bool"},
		{name: "r", typ: "bool", oneD: true},
		{name: "separate", short: "s", typ: "bool"},
		{name: "sandbox", typ: "bool"},
		{name: "unbuffered", short: "u", typ: "bool"},
		{name: "null-data", short: "z", typ: "bool"},
		{name: "help", typ: "bool"},
		{name: "version", typ: "bool"},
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
	if quiet.Description != "suppress automatic printing of pattern space" {
		t.Errorf("quiet description = %q", quiet.Description)
	}
	inPlace, _ := hasFlag(entry, "in-place")
	if inPlace.Description != "edit files in place (makes backup if SUFFIX supplied)" {
		t.Errorf("in-place description = %q", inPlace.Description)
	}
	extended, _ := hasFlag(entry, "regexp-extended")
	wantExtended := "use extended regular expressions in the script (for portability use POSIX -E)."
	if extended.Description != wantExtended {
		t.Errorf("regexp-extended description = %q, want %q", extended.Description, wantExtended)
	}
	version, _ := hasFlag(entry, "version")
	if version.Description != "output version information and exit" {
		t.Errorf("version description = %q", version.Description)
	}

	script, ok := argOf(entry, "script")
	if !ok || script.Required || script.Variadic {
		t.Fatalf("script arg wrong: %+v", script)
	}
	input, ok := argOf(entry, "input-file")
	if !ok || input.Required || !input.Variadic {
		t.Fatalf("input-file arg wrong: %+v", input)
	}
	if len(entry.Args) != 2 {
		t.Fatalf("args = %+v", entry.Args)
	}
}

func TestID(t *testing.T) {
	if got := New().ID(); got != "sed" {
		t.Errorf("New().ID() = %q, want sed", got)
	}
	if got := ID(); got != "sed" {
		t.Errorf("ID() = %q, want sed", got)
	}
}
