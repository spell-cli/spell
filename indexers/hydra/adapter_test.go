package hydra

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"spell/internal/spellbook"
)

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

func assertASCII(t *testing.T, what, text string) {
	t.Helper()
	for _, r := range text {
		if r > 127 || (r < 32 && r != '\n') {
			t.Fatalf("%s contains non-ASCII rune %q in %q", what, r, text)
		}
	}
}

func hasFlag(entry spellbook.Entry, name string) (spellbook.Flag, bool) {
	for _, flag := range entry.Flags {
		if flag.Name == name {
			return flag, true
		}
	}
	return spellbook.Flag{}, false
}

func hasArg(entry spellbook.Entry, name string) (spellbook.Arg, bool) {
	for _, arg := range entry.Args {
		if arg.Name == name {
			return arg, true
		}
	}
	return spellbook.Arg{}, false
}

func TestIndexMetadataAndDeterminism(t *testing.T) {
	result := indexFixtures(t)
	if New().ID() != "hydra" {
		t.Fatalf("ID() = %q, want hydra", New().ID())
	}
	if result.Tool.ID != "hydra" || result.Tool.Name != "hydra" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "9.5" {
		t.Fatalf("version = %q, want 9.5", result.Tool.Version)
	}
	if result.Tool.SourceKind != "help" || result.Tool.SourceRef == "" || result.Tool.AdapterVersion == "" || result.Tool.Summary == "" {
		t.Fatalf("incomplete tool metadata: %+v", result.Tool)
	}
	if len(result.Entries) != 1 {
		t.Fatalf("entry count = %d, want 1", len(result.Entries))
	}
	again := indexFixtures(t)
	first, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(again)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("Index output is not deterministic")
	}
}

func TestRootEntryAndArgs(t *testing.T) {
	result := indexFixtures(t)
	entry := result.Entries[0]
	if err := entry.Validate(); err != nil {
		t.Fatalf("entry validate: %v", err)
	}
	if entry.ID != "hydra" || entry.Tool != "hydra" {
		t.Fatalf("entry identity = %q/%q", entry.ID, entry.Tool)
	}
	if len(entry.Path) != 0 {
		t.Fatalf("root path = %v, want empty", entry.Path)
	}
	if !strings.HasPrefix(entry.Synopsis, "hydra [[[-l LOGIN|-L FILE]") {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	if len(entry.Usage) != 1 || entry.Usage[0] != entry.Synopsis {
		t.Fatalf("usage = %v", entry.Usage)
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
	}
	if len(entry.Examples) < 4 {
		t.Fatalf("examples = %d, want at least 4", len(entry.Examples))
	}
	if !strings.Contains(entry.Explanation, "Supported services:") || !strings.Contains(entry.Explanation, "ssh") {
		t.Fatalf("explanation missing services: %q", entry.Explanation)
	}
	for _, want := range []string{"login", "password", "crack", "network", "ssh"} {
		if !strings.Contains(entry.Intent, want) {
			t.Fatalf("intent %q missing %q", entry.Intent, want)
		}
	}
	if len(entry.Args) != 3 {
		t.Fatalf("args = %+v, want 3", entry.Args)
	}
	for _, name := range []string{"server", "service", "opt"} {
		arg, ok := hasArg(entry, name)
		if !ok || strings.TrimSpace(arg.Description) == "" {
			t.Fatalf("arg %q missing or empty: %+v", name, arg)
		}
		assertASCII(t, "arg "+arg.Name, arg.Name+" "+arg.Description)
	}
	assertASCII(t, "summary", entry.Summary)
	assertASCII(t, "explanation", entry.Explanation)
	assertASCII(t, "intent", entry.Intent)
}

func TestRepresentativeFlags(t *testing.T) {
	entry := indexFixtures(t).Entries[0]
	if len(entry.Flags) != 35 {
		t.Fatalf("flag count = %d, want 35", len(entry.Flags))
	}
	checks := []struct {
		name string
		typ  string
	}{
		{"R", "bool"},
		{"s", "PORT"},
		{"l", "LOGIN"},
		{"L", "FILE"},
		{"p", "PASS"},
		{"P", "FILE"},
		{"x", "MIN:MAX:CHARSET"},
		{"e", "nsr"},
		{"C", "FILE"},
		{"M", "FILE"},
		{"o", "FILE"},
		{"b", "FORMAT"},
		{"f", "bool"},
		{"F", "bool"},
		{"w", "TIME"},
		{"W", "TIME"},
		{"4", "bool"},
		{"6", "bool"},
		{"v", "bool"},
		{"m", "OPT"},
		{"h", "bool"},
	}
	for _, check := range checks {
		flag, ok := hasFlag(entry, check.name)
		if !ok {
			t.Fatalf("missing flag %q", check.name)
		}
		if flag.Type != check.typ || !flag.SingleDash || strings.TrimSpace(flag.Description) == "" {
			t.Fatalf("flag %q = %+v, want type %q single-dash with description", check.name, flag, check.typ)
		}
	}
	for _, name := range []string{"R", "l", "p", "x", "e", "M", "o", "b", "t", "T", "c", "K", "q", "U", "m", "h"} {
		flag, ok := hasFlag(entry, name)
		if !ok {
			t.Fatalf("missing flag %q", name)
		}
		assertASCII(t, "flag "+flag.Name, flag.Name+" "+flag.Type+" "+flag.Description)
	}
	if flag, _ := hasFlag(entry, "R"); !strings.Contains(flag.Description, "restore") {
		t.Fatalf("R description = %q", flag.Description)
	}
	if flag, _ := hasFlag(entry, "b"); !strings.Contains(flag.Description, "json") {
		t.Fatalf("b description = %q", flag.Description)
	}
	if flag, _ := hasFlag(entry, "x"); !strings.Contains(flag.Description, "bruteforce") {
		t.Fatalf("x description = %q", flag.Description)
	}
}
