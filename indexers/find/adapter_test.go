package find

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
	if result.Tool.ID != "find" || result.Tool.Name != "find" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "4.9.0" {
		t.Fatalf("version = %q, want 4.9.0", result.Tool.Version)
	}
	if result.Tool.SourceKind != "help" {
		t.Fatalf("source kind = %q, want help", result.Tool.SourceKind)
	}
	if !strings.Contains(result.Tool.SourceRef, "4.9.0") || !strings.Contains(result.Tool.SourceRef, "err0r") {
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
	if entry.ID != "find" || entry.Tool != "find" || len(entry.Path) != 0 {
		t.Fatalf("root entry identity wrong: %+v", entry)
	}
	if entry.Summary != "Search for files in a directory hierarchy" {
		t.Fatalf("summary = %q", entry.Summary)
	}
	if entry.Synopsis != "find [-H] [-L] [-P] [-Olevel] [-D debugopts] [path...] [expression]" {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	if len(entry.Usage) != 1 || entry.Usage[0] != entry.Synopsis {
		t.Fatalf("usage = %v", entry.Usage)
	}
	if !strings.Contains(entry.Explanation, "Default path is the current directory") {
		t.Fatalf("explanation = %q", entry.Explanation)
	}
	if !strings.Contains(entry.Explanation, "operators, options, tests, and actions") {
		t.Fatalf("explanation missing expression summary: %q", entry.Explanation)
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
	if len(entry.Flags) != 80 {
		t.Fatalf("flag count = %d, want 80", len(entry.Flags))
	}
	for _, want := range []string{"find", "search", "files", "directories", "names"} {
		if !strings.Contains(" "+entry.Intent+" ", " "+want+" ") {
			t.Fatalf("intent %q missing %q", entry.Intent, want)
		}
	}

	checks := []struct {
		name string
		typ  string
		oneD bool
	}{
		{name: "name", typ: "PATTERN", oneD: true},
		{name: "iname", typ: "PATTERN", oneD: true},
		{name: "type", typ: "[bcdpflsD]", oneD: true},
		{name: "mtime", typ: "N", oneD: true},
		{name: "size", typ: "N[bcwkMG]", oneD: true},
		{name: "perm", typ: "[-/]MODE", oneD: true},
		{name: "newer", typ: "FILE", oneD: true},
		{name: "maxdepth", typ: "LEVELS", oneD: true},
		{name: "files0-from", typ: "FILE", oneD: true},
		{name: "regextype", typ: "TYPE", oneD: true},
		{name: "delete", typ: "bool", oneD: true},
		{name: "printf", typ: "FORMAT", oneD: true},
		{name: "fprintf", typ: "FILE FORMAT", oneD: true},
		{name: "exec", typ: "COMMAND", oneD: true},
		{name: "execdir", typ: "COMMAND", oneD: true},
		{name: "ok", typ: "COMMAND", oneD: true},
		{name: "not", typ: "EXPR", oneD: true},
		{name: "H", typ: "bool", oneD: true},
		{name: "L", typ: "bool", oneD: true},
		{name: "P", typ: "bool", oneD: true},
		{name: "D", typ: "debugopts", oneD: true},
		{name: "Olevel", typ: "bool", oneD: true},
		{name: "help", typ: "bool", oneD: false},
		{name: "version", typ: "bool", oneD: false},
	}
	for _, want := range checks {
		flag, ok := hasFlag(entry, want.name)
		if !ok {
			t.Fatalf("flag %q missing", want.name)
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
	help, _ := hasFlag(entry, "help")
	if help.Description != "display this help and exit" {
		t.Errorf("help description = %q", help.Description)
	}
	version, _ := hasFlag(entry, "version")
	if version.Description != "output version information and exit" {
		t.Errorf("version description = %q", version.Description)
	}

	path, ok := argOf(entry, "path")
	if !ok || path.Required || !path.Variadic {
		t.Fatalf("path arg wrong: %+v", path)
	}
	expr, ok := argOf(entry, "expression")
	if !ok || expr.Required || expr.Variadic {
		t.Fatalf("expression arg wrong: %+v", expr)
	}
	if len(entry.Args) != 2 {
		t.Fatalf("args = %+v", entry.Args)
	}
}

func TestID(t *testing.T) {
	if got := New().ID(); got != "find" {
		t.Errorf("New().ID() = %q, want find", got)
	}
	if got := ID(); got != "find" {
		t.Errorf("ID() = %q, want find", got)
	}
}
