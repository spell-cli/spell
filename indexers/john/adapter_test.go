package john

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"spell/internal/spellbook"
)

func loadHelpFixture() (string, error) {
	data, err := os.ReadFile("fixtures/help.json")
	if err != nil {
		return "", err
	}
	var texts map[string]string
	if err := json.Unmarshal(data, &texts); err != nil {
		return "", err
	}
	return texts[""], nil
}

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
	if New().ID() != "john" {
		t.Fatalf("ID() = %q, want john", New().ID())
	}
	if result.Tool.ID != "john" || result.Tool.Name != "john" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "1.9.0" {
		t.Fatalf("version = %q, want 1.9.0", result.Tool.Version)
	}
	if result.Tool.SourceKind != "manpage" || result.Tool.SourceRef == "" || result.Tool.AdapterVersion == "" || result.Tool.Summary == "" {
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
	if entry.ID != "john" || entry.Tool != "john" {
		t.Fatalf("entry identity = %q/%q", entry.ID, entry.Tool)
	}
	if len(entry.Path) != 0 {
		t.Fatalf("root path = %v, want empty", entry.Path)
	}
	if entry.Synopsis != "john [OPTIONS] [PASSWORD-FILES]" {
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
	if len(entry.Args) != 1 {
		t.Fatalf("args = %+v, want 1", entry.Args)
	}
	arg := entry.Args[0]
	if arg.Name != "password-files" || arg.Required || !arg.Variadic || arg.Description == "" {
		t.Fatalf("password-files arg = %+v", arg)
	}
	if !strings.Contains(entry.Explanation, "incremental") || !strings.Contains(entry.Explanation, "DES") {
		t.Fatalf("explanation = %q", entry.Explanation)
	}
	for _, want := range []string{"password", "crack", "wordlist", "incremental", "restore"} {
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
	if len(entry.Flags) != 21 {
		t.Fatalf("flag count = %d, want 21", len(entry.Flags))
	}
	checks := []struct {
		name string
		typ  string
	}{
		{"single", "bool"},
		{"wordlist", "FILE"},
		{"stdin", "bool"},
		{"rules", "bool"},
		{"incremental", "MODE"},
		{"external", "MODE"},
		{"stdout", "LENGTH"},
		{"restore", "NAME"},
		{"session", "NAME"},
		{"status", "NAME"},
		{"make-charset", "FILE"},
		{"show", "bool"},
		{"test", "TIME"},
		{"users", "[-]LOGIN|UID[,..]"},
		{"groups", "[-]GID[,..]"},
		{"shells", "[-]SHELL[,..]"},
		{"salts", "[-]N"},
		{"save-memory", "LEVEL"},
		{"node", "MIN[-MAX]/TOTAL"},
		{"fork", "N"},
		{"format", "NAME"},
	}
	for _, check := range checks {
		flag, ok := hasFlag(entry, check.name)
		if !ok {
			t.Fatalf("missing flag %q", check.name)
		}
		if flag.Type != check.typ || strings.TrimSpace(flag.Description) == "" {
			t.Fatalf("flag %q = %+v, want type %q with description", check.name, flag, check.typ)
		}
		if strings.HasPrefix(flag.Name, "-") {
			t.Fatalf("flag name %q has leading dash", flag.Name)
		}
		assertASCII(t, "flag "+flag.Name, flag.Name+" "+flag.Type+" "+flag.Description)
	}
	format, _ := hasFlag(entry, "format")
	if !strings.Contains(format.Description, "bcrypt") {
		t.Fatalf("format description did not include continuation: %q", format.Description)
	}
	wordlist, _ := hasFlag(entry, "wordlist")
	if !strings.Contains(wordlist.Description, "FILE") {
		t.Fatalf("wordlist description = %q", wordlist.Description)
	}
}

func TestParseManOptions(t *testing.T) {
	result := indexFixtures(t)
	raw, err := loadHelpFixture()
	if err != nil {
		t.Fatal(err)
	}
	manFlags := parseManOptions(raw)
	if len(manFlags) != 19 {
		t.Fatalf("man option count = %d, want 19", len(manFlags))
	}
	byName := make(map[string]spellbook.Flag, len(manFlags))
	for _, flag := range manFlags {
		byName[flag.Name] = flag
		assertASCII(t, "man flag "+flag.Name, flag.Name+" "+flag.Type+" "+flag.Description)
	}
	if _, ok := byName["make-charset"]; !ok {
		t.Fatal("man option makechars was not mapped to make-charset")
	}
	if _, ok := byName["save-memory"]; !ok {
		t.Fatal("man option savemem was not mapped to save-memory")
	}
	show, ok := byName["show"]
	if !ok || !strings.Contains(show.Description, "cracked passwords") {
		t.Fatalf("man show option = %+v", show)
	}
	rules, ok := byName["rules"]
	if !ok || !strings.Contains(rules.Description, "List.Rules:Wordlist") || !strings.Contains(rules.Description, "requires the -wordlist option") {
		t.Fatalf("man rules option = %+v", rules)
	}
	shells, ok := byName["shells"]
	if !ok || !strings.Contains(shells.Description, "bad shell") {
		t.Fatalf("man shells option = %+v", shells)
	}
	if len(result.Entries) != 1 {
		t.Fatal("unexpected fixture index result")
	}
}
