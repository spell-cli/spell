package awk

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
	if result.Tool.ID != "awk" || result.Tool.Name != "awk" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "5.2.1" {
		t.Fatalf("version = %q, want 5.2.1", result.Tool.Version)
	}
	if result.Tool.SourceKind != "help" {
		t.Fatalf("source kind = %q, want help", result.Tool.SourceKind)
	}
	if !strings.Contains(result.Tool.SourceRef, "5.2.1") || !strings.Contains(result.Tool.SourceRef, "err0r") {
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
	if entry.ID != "awk" || entry.Tool != "awk" || len(entry.Path) != 0 {
		t.Fatalf("root entry identity wrong: %+v", entry)
	}
	if entry.Summary != "Pattern scanning and processing language" {
		t.Fatalf("summary = %q", entry.Summary)
	}
	if len(entry.Usage) != 2 {
		t.Fatalf("usage = %v, want two usage lines", entry.Usage)
	}
	if entry.Synopsis != "awk [POSIX or GNU style options] -f progfile [--] file ..." {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	if entry.Usage[0] != entry.Synopsis {
		t.Fatalf("usage[0] = %q", entry.Usage[0])
	}
	if entry.Usage[1] != "awk [POSIX or GNU style options] [--] 'program' file ..." {
		t.Fatalf("usage[1] = %q", entry.Usage[1])
	}
	if !strings.Contains(entry.Explanation, "gawk is a pattern scanning and processing language.") {
		t.Fatalf("explanation = %q", entry.Explanation)
	}
	if !strings.Contains(entry.Explanation, "By default it reads standard input and writes standard output.") {
		t.Fatalf("explanation missing default behavior: %q", entry.Explanation)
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
	if len(entry.Flags) != 28 {
		t.Fatalf("flag count = %d, want 28", len(entry.Flags))
	}
	for _, want := range []string{"awk", "fields", "columns", "text", "processing", "pattern"} {
		if !strings.Contains(" "+entry.Intent+" ", " "+want+" ") {
			t.Fatalf("intent %q missing %q", entry.Intent, want)
		}
	}

	checks := []struct {
		name  string
		short string
		typ   string
	}{
		{name: "file", short: "f", typ: "progfile"},
		{name: "field-separator", short: "F", typ: "fs"},
		{name: "assign", short: "v", typ: "var=val"},
		{name: "characters-as-bytes", short: "b", typ: "bool"},
		{name: "traditional", short: "c", typ: "bool"},
		{name: "copyright", short: "C", typ: "bool"},
		{name: "dump-variables", short: "d", typ: "file"},
		{name: "debug", short: "D", typ: "file"},
		{name: "source", short: "e", typ: "program-text"},
		{name: "exec", short: "E", typ: "file"},
		{name: "gen-pot", short: "g", typ: "bool"},
		{name: "help", short: "h", typ: "bool"},
		{name: "include", short: "i", typ: "includefile"},
		{name: "trace", short: "I", typ: "bool"},
		{name: "load", short: "l", typ: "library"},
		{name: "lint", short: "L", typ: "fatal|invalid|no-ext"},
		{name: "bignum", short: "M", typ: "bool"},
		{name: "use-lc-numeric", short: "N", typ: "bool"},
		{name: "non-decimal-data", short: "n", typ: "bool"},
		{name: "pretty-print", short: "o", typ: "file"},
		{name: "optimize", short: "O", typ: "bool"},
		{name: "profile", short: "p", typ: "file"},
		{name: "posix", short: "P", typ: "bool"},
		{name: "re-interval", short: "r", typ: "bool"},
		{name: "no-optimize", short: "s", typ: "bool"},
		{name: "sandbox", short: "S", typ: "bool"},
		{name: "lint-old", short: "t", typ: "bool"},
		{name: "version", short: "V", typ: "bool"},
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
		if flag.SingleDash {
			t.Errorf("flag %q should not be single dash", want.name)
		}
		if flag.Description == "" {
			t.Errorf("flag %q has empty description", want.name)
		}
	}
	file, _ := hasFlag(entry, "file")
	if file.Description != "POSIX standard option" {
		t.Errorf("file description = %q", file.Description)
	}
	sandbox, _ := hasFlag(entry, "sandbox")
	if sandbox.Description != "GNU awk extension option" {
		t.Errorf("sandbox description = %q", sandbox.Description)
	}

	program, ok := argOf(entry, "program")
	if !ok || program.Required || program.Variadic {
		t.Fatalf("program arg wrong: %+v", program)
	}
	input, ok := argOf(entry, "file")
	if !ok || input.Required || !input.Variadic {
		t.Fatalf("file arg wrong: %+v", input)
	}
	if len(entry.Args) != 2 {
		t.Fatalf("args = %+v", entry.Args)
	}

	if len(entry.Examples) != 2 {
		t.Fatalf("examples = %+v", entry.Examples)
	}
	if entry.Examples[0].Command != "awk '{ sum += $1 }; END { print sum }' file" {
		t.Fatalf("example[0] = %+v", entry.Examples[0])
	}
	if entry.Examples[1].Command != "awk -F: '{ print $1 }' /etc/passwd" {
		t.Fatalf("example[1] = %+v", entry.Examples[1])
	}
}

func TestID(t *testing.T) {
	if got := New().ID(); got != "awk" {
		t.Errorf("New().ID() = %q, want awk", got)
	}
	if got := ID(); got != "awk" {
		t.Errorf("ID() = %q, want awk", got)
	}
}
