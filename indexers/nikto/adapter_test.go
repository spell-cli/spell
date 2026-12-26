package nikto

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
	if New().ID() != "nikto" {
		t.Fatalf("ID() = %q, want nikto", New().ID())
	}
	if result.Tool.ID != "nikto" || result.Tool.Name != "nikto" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "2.1.5" {
		t.Fatalf("version = %q, want 2.1.5", result.Tool.Version)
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
	if entry.ID != "nikto" || entry.Tool != "nikto" {
		t.Fatalf("entry identity = %q/%q", entry.ID, entry.Tool)
	}
	if len(entry.Path) != 0 {
		t.Fatalf("root path = %v, want empty", entry.Path)
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
	}
	if len(entry.Examples) < 4 {
		t.Fatalf("examples = %d, want at least 4", len(entry.Examples))
	}
	if !strings.Contains(entry.Explanation, "web servers") {
		t.Fatalf("explanation = %q", entry.Explanation)
	}
	for _, want := range []string{"web", "server", "scan", "scanner", "vulnerability"} {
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
	if len(entry.Flags) < 30 {
		t.Fatalf("flag count = %d, want at least 30", len(entry.Flags))
	}
	host, ok := hasFlag(entry, "host")
	if !ok || host.Type != "value" || !host.SingleDash || !strings.Contains(host.Description, "Target host") {
		t.Fatalf("host flag wrong: %+v", host)
	}
	port, ok := hasFlag(entry, "port")
	if !ok || port.Type != "value" || !strings.Contains(port.Description, "default 80") {
		t.Fatalf("port flag wrong: %+v", port)
	}
	help, ok := hasFlag(entry, "Help")
	if !ok || help.Type != "bool" || !help.SingleDash || !strings.Contains(help.Description, "Extended help") {
		t.Fatalf("Help flag wrong: %+v", help)
	}
	ssl, ok := hasFlag(entry, "ssl")
	if !ok || ssl.Type != "bool" {
		t.Fatalf("ssl flag wrong: %+v", ssl)
	}
	tuning, ok := hasFlag(entry, "Tuning")
	if !ok || tuning.Type != "value" || !strings.Contains(tuning.Description, "SQL Injection") || !strings.Contains(tuning.Description, "Denial of Service") {
		t.Fatalf("Tuning flag wrong: %+v", tuning)
	}
	display, ok := hasFlag(entry, "Display")
	if !ok || !strings.Contains(display.Description, "Show redirects") || !strings.Contains(display.Description, "Verbose output") {
		t.Fatalf("Display flag wrong: %+v", display)
	}
	format, ok := hasFlag(entry, "Format")
	if !ok || !strings.Contains(format.Description, "csv") || !strings.Contains(format.Description, "XML Format") {
		t.Fatalf("Format flag wrong: %+v", format)
	}
	for _, name := range []string{"config", "output", "Plugins", "id", "timeout", "vhost", "no404", "nossl", "update", "Version"} {
		flag, ok := hasFlag(entry, name)
		if !ok {
			t.Fatalf("missing flag %q", name)
		}
		if strings.HasPrefix(flag.Name, "-") || strings.HasSuffix(flag.Name, "+") {
			t.Fatalf("flag name %q contains marker characters", flag.Name)
		}
		assertASCII(t, "flag "+flag.Name, flag.Name+" "+flag.Description)
	}
	for _, flag := range entry.Flags {
		if strings.Contains(flag.Description, "+ requires a value") {
			t.Fatalf("flag %q absorbed the plus-marker footer", flag.Name)
		}
	}
}
