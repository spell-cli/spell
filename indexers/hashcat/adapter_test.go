package hashcat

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
	if New().ID() != "hashcat" {
		t.Fatalf("ID() = %q, want hashcat", New().ID())
	}
	if result.Tool.ID != "hashcat" || result.Tool.Name != "hashcat" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "6.2.6" {
		t.Fatalf("version = %q, want 6.2.6", result.Tool.Version)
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

func TestRootEntryAndModes(t *testing.T) {
	result := indexFixtures(t)
	entry := result.Entries[0]
	if err := entry.Validate(); err != nil {
		t.Fatalf("entry validate: %v", err)
	}
	if entry.ID != "hashcat" || entry.Tool != "hashcat" {
		t.Fatalf("entry identity = %q/%q", entry.ID, entry.Tool)
	}
	if len(entry.Path) != 0 {
		t.Fatalf("root path = %v, want empty", entry.Path)
	}
	wantSynopsis := "hashcat [options]... hash|hashfile|hccapxfile [dictionary|mask|directory]..."
	if entry.Synopsis != wantSynopsis {
		t.Fatalf("synopsis = %q, want %q", entry.Synopsis, wantSynopsis)
	}
	if len(entry.Usage) != 1 || entry.Usage[0] != wantSynopsis {
		t.Fatalf("usage = %v", entry.Usage)
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
	}
	if len(entry.Examples) < 5 {
		t.Fatalf("examples = %d, want at least 5", len(entry.Examples))
	}
	if len(entry.Args) != 2 {
		t.Fatalf("args = %+v, want 2", entry.Args)
	}
	if entry.Args[0].Name != "hash" || !entry.Args[0].Required {
		t.Fatalf("first arg = %+v, want required hash", entry.Args[0])
	}
	if entry.Args[1].Name != "dictionary" || entry.Args[1].Required || !entry.Args[1].Variadic {
		t.Fatalf("second arg = %+v, want optional variadic dictionary", entry.Args[1])
	}
	for _, want := range []string{"Attack modes:", "0 Straight", "1 Combination", "3 Brute-force", "9 Association", "Documented hash modes include", "0 MD5", "1000 NTLM", "3200 bcrypt", "22000 WPA-PBKDF2-PMKID+EAPOL", "473 hash modes"} {
		if !strings.Contains(entry.Explanation, want) {
			t.Fatalf("explanation missing %q: %q", want, entry.Explanation)
		}
	}
	for _, want := range []string{"password", "hash", "crack", "wordlist", "mask", "md5", "ntlm", "bcrypt", "wpa", "straight"} {
		if !strings.Contains(entry.Intent, want) {
			t.Fatalf("intent missing %q", want)
		}
	}
	assertASCII(t, "summary", entry.Summary)
	assertASCII(t, "explanation", entry.Explanation)
	assertASCII(t, "intent", entry.Intent)
}

func TestRepresentativeFlags(t *testing.T) {
	entry := indexFixtures(t).Entries[0]
	if len(entry.Flags) != 114 {
		t.Fatalf("flag count = %d, want 114", len(entry.Flags))
	}
	checks := []struct {
		name  string
		short string
		typ   string
	}{
		{"hash-type", "m", "Num"},
		{"attack-mode", "a", "Num"},
		{"version", "V", "bool"},
		{"help", "h", "bool"},
		{"quiet", "", "bool"},
		{"force", "", "bool"},
		{"hex-salt", "", "bool"},
		{"custom-charset1", "1", "CS"},
		{"separator", "p", "Char"},
		{"rules-file", "r", "File"},
		{"brain-password", "", "Str"},
		{"backend-info", "I", "bool"},
		{"outfile", "o", "File"},
		{"potfile-path", "", "File"},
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
		assertASCII(t, "flag "+flag.Name, flag.Name+" "+flag.Short+" "+flag.Type+" "+flag.Description)
	}
	if flag, _ := hasFlag(entry, "hash-type"); !strings.Contains(flag.Description, "Hash-type") {
		t.Fatalf("hash-type description = %q", flag.Description)
	}
	if flag, _ := hasFlag(entry, "brain-password"); !strings.Contains(flag.Description, "Brain server") {
		t.Fatalf("brain-password description = %q", flag.Description)
	}
}

func TestParseHelpModes(t *testing.T) {
	raw, err := loadHelpFixture()
	if err != nil {
		t.Fatal(err)
	}
	parsed := parseHelp(raw)
	if len(parsed.attackModes) != 6 {
		t.Fatalf("attack modes = %d, want 6: %+v", len(parsed.attackModes), parsed.attackModes)
	}
	if parsed.attackModes[0].ID != "0" || parsed.attackModes[0].Name != "Straight" {
		t.Fatalf("first attack mode = %+v", parsed.attackModes[0])
	}
	if len(parsed.hashModes) != 473 {
		t.Fatalf("hash modes = %d, want 473", len(parsed.hashModes))
	}
	found := make(map[string]string, len(parsed.hashModes))
	for _, mode := range parsed.hashModes {
		found[mode.ID] = mode.Name
	}
	for id, name := range map[string]string{
		"0":     "MD5",
		"100":   "SHA1",
		"1000":  "NTLM",
		"3200":  "bcrypt $2*$, Blowfish (Unix)",
		"22000": "WPA-PBKDF2-PMKID+EAPOL",
	} {
		if found[id] != name {
			t.Fatalf("hash mode %s = %q, want %q", id, found[id], name)
		}
	}
}
