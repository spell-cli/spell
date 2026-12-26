package sqlmap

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

func TestIndexMetadataAndDeterminism(t *testing.T) {
	result := indexFixtures(t)
	if New().ID() != "sqlmap" {
		t.Fatalf("ID() = %q, want sqlmap", New().ID())
	}
	if result.Tool.ID != "sqlmap" || result.Tool.Name != "sqlmap" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "1.8.4" {
		t.Fatalf("version = %q, want 1.8.4", result.Tool.Version)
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

func TestRootEntry(t *testing.T) {
	result := indexFixtures(t)
	entry := result.Entries[0]
	if err := entry.Validate(); err != nil {
		t.Fatalf("entry validate: %v", err)
	}
	if entry.ID != "sqlmap" || entry.Tool != "sqlmap" {
		t.Fatalf("entry identity = %q/%q", entry.ID, entry.Tool)
	}
	if len(entry.Path) != 0 {
		t.Fatalf("root path = %v, want empty", entry.Path)
	}
	if entry.Synopsis != "python3 sqlmap [options]" {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	if len(entry.Usage) != 1 || entry.Usage[0] != entry.Synopsis {
		t.Fatalf("usage = %v", entry.Usage)
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
	}
	if len(entry.Examples) < 5 {
		t.Fatalf("examples = %d, want at least 5", len(entry.Examples))
	}
	if !strings.Contains(entry.Explanation, "target") || !strings.Contains(entry.Explanation, "request") {
		t.Fatalf("explanation missing option categories: %q", entry.Explanation)
	}
	for _, want := range []string{"sql", "injection", "database", "enumeration"} {
		if !strings.Contains(entry.Intent, want) {
			t.Fatalf("intent %q missing %q", entry.Intent, want)
		}
	}
	assertASCII(t, "summary", entry.Summary)
	assertASCII(t, "explanation", entry.Explanation)
	assertASCII(t, "intent", entry.Intent)
}

func TestRepresentativeFlags(t *testing.T) {
	entry := indexFixtures(t).Entries[0]
	if len(entry.Flags) < 120 {
		t.Fatalf("flag count = %d, want at least 120", len(entry.Flags))
	}
	checks := []struct {
		name  string
		short string
		typ   string
	}{
		{"help", "h", "bool"},
		{"url", "u", "URL"},
		{"data", "", "DATA"},
		{"level", "", "LEVEL"},
		{"risk", "", "RISK"},
		{"batch", "", "bool"},
		{"dump", "", "bool"},
		{"os-cmd", "", "OSCMD"},
		{"dbms", "", "DBMS"},
		{"tamper", "", "TAMPER"},
		{"user-agent", "A", "AGENT"},
		{"header", "H", "HEADER"},
	}
	for _, check := range checks {
		flag, ok := hasFlag(entry, check.name)
		if !ok {
			t.Fatalf("missing flag %q", check.name)
		}
		if flag.Short != check.short || flag.Type != check.typ {
			t.Fatalf("flag %q = short %q type %q, want short %q type %q", check.name, flag.Short, flag.Type, check.short, check.typ)
		}
		if strings.TrimSpace(flag.Description) == "" {
			t.Fatalf("flag %q has empty description", check.name)
		}
		assertASCII(t, "flag "+flag.Name, flag.Name+" "+flag.Description)
	}
	if _, ok := hasFlag(entry, "user.."); ok {
		t.Fatal("truncated help name user.. should be normalized to user-agent")
	}
	hh, ok := hasFlag(entry, "hh")
	if !ok || !hh.SingleDash {
		t.Fatalf("hh flag = %+v, want single-dash", hh)
	}
	evalFlag, ok := hasFlag(entry, "eval")
	if !ok || !strings.Contains(evalFlag.Description, "hashlib") {
		t.Fatalf("eval description did not include continuation: %+v", evalFlag)
	}
	for _, flag := range entry.Flags {
		if strings.HasPrefix(flag.Name, "-") {
			t.Fatalf("flag name %q has leading dash", flag.Name)
		}
	}
}
