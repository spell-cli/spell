package gpg

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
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
			t.Fatalf("%s contains non ASCII rune %q in %q", what, r, text)
		}
	}
}

func TestIndexValidAndDeterministic(t *testing.T) {
	if got := New().ID(); got != "gpg" {
		t.Fatalf("ID = %q, want gpg", got)
	}
	result := indexFixtures(t)
	if result.Tool.ID != "gpg" || result.Tool.Name != "gpg" {
		t.Fatalf("unexpected tool metadata: %+v", result.Tool)
	}
	if result.Tool.Version != "2.4.4" {
		t.Fatalf("version = %q, want 2.4.4", result.Tool.Version)
	}
	if result.Tool.SourceKind != "manpage" {
		t.Fatalf("source kind = %q, want manpage", result.Tool.SourceKind)
	}
	if result.Tool.SourceRef == "" || !strings.Contains(result.Tool.SourceRef, "2.4.4") {
		t.Fatalf("source ref = %q, want pinned 2.4.4", result.Tool.SourceRef)
	}
	if result.Tool.AdapterVersion != "1" {
		t.Fatalf("adapter version = %q, want 1", result.Tool.AdapterVersion)
	}
	if result.Tool.Summary != "OpenPGP encryption and signing tool" {
		t.Fatalf("tool summary = %q", result.Tool.Summary)
	}
	if len(result.Entries) != 1 {
		t.Fatalf("entry count = %d, want 1", len(result.Entries))
	}

	entry := result.Entries[0]
	if err := entry.Validate(); err != nil {
		t.Fatalf("entry %q: %v", entry.ID, err)
	}
	if entry.ID != "gpg" || entry.Tool != "gpg" {
		t.Fatalf("entry id/tool = %q/%q", entry.ID, entry.Tool)
	}
	if len(entry.Path) != 0 {
		t.Fatalf("root entry path = %v, want empty", entry.Path)
	}
	if entry.Summary == "" || entry.Explanation == "" {
		t.Fatalf("empty summary or explanation: %q / %q", entry.Summary, entry.Explanation)
	}
	if entry.Synopsis == "" || len(entry.Usage) == 0 {
		t.Fatalf("missing usage/synopsis: %q / %v", entry.Synopsis, entry.Usage)
	}
	if len(entry.Flags) < 300 {
		t.Fatalf("flag count = %d, want comprehensive documented options", len(entry.Flags))
	}
	for _, flag := range entry.Flags {
		if strings.TrimSpace(flag.Description) == "" {
			t.Fatalf("flag %q has an empty description", flag.Name)
		}
		if strings.TrimSpace(flag.Name) == "" || strings.HasPrefix(flag.Name, "--") {
			t.Fatalf("invalid flag name %q", flag.Name)
		}
		assertASCII(t, "flag "+flag.Name, flag.Description)
	}
	assertASCII(t, "summary", entry.Summary)
	assertASCII(t, "explanation", entry.Explanation)
	assertASCII(t, "intent", entry.Intent)
	assertASCII(t, "synopsis", entry.Synopsis)
	for _, usage := range entry.Usage {
		assertASCII(t, "usage", usage)
	}
	for _, arg := range entry.Args {
		assertASCII(t, "arg", arg.Name)
		assertASCII(t, "arg description", arg.Description)
	}
	for _, example := range entry.Examples {
		assertASCII(t, "example", example.Command)
		assertASCII(t, "example description", example.Description)
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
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

func TestRepresentativeFlags(t *testing.T) {
	entry := indexFixtures(t).Entries[0]

	for _, want := range []string{"encrypt", "decrypt", "sign", "verify", "key", "keys", "import", "export", "armor", "symmetric"} {
		if !containsWord(entry.Intent, want) {
			t.Fatalf("intent %q missing %q", entry.Intent, want)
		}
	}

	checks := []struct {
		name  string
		short string
	}{
		{"encrypt", "e"},
		{"decrypt", "d"},
		{"sign", "s"},
		{"symmetric", "c"},
		{"detach-sign", "b"},
		{"list-keys", "k"},
		{"list-secret-keys", "K"},
		{"armor", "a"},
		{"recipient", "r"},
		{"local-user", "u"},
		{"output", "o"},
		{"verbose", "v"},
		{"quiet", "q"},
		{"dry-run", "n"},
		{"interactive", "i"},
		{"textmode", "t"},
		{"compress-level", "z"},
		{"help", "h"},
	}
	for _, check := range checks {
		flag, ok := hasFlag(entry, check.name)
		if !ok {
			t.Fatalf("missing flag %q", check.name)
		}
		if flag.Short != check.short {
			t.Fatalf("flag %q short = %q, want %q", check.name, flag.Short, check.short)
		}
		if flag.Description == "" {
			t.Fatalf("flag %q has an empty description", check.name)
		}
	}
	for _, name := range []string{
		"verify",
		"clear-sign",
		"import",
		"export",
		"export-secret-keys",
		"delete-keys",
		"delete-secret-keys",
		"edit-key",
		"generate-key",
		"full-generate-key",
		"fingerprint",
		"list-packets",
		"homedir",
		"batch",
		"yes",
		"no",
		"status-fd",
		"command-fd",
		"passphrase-fd",
		"options",
		"default-key",
		"keyring",
		"no-default-keyring",
		"cipher-algo",
		"digest-algo",
		"compress-algo",
		"with-colons",
		"server",
	} {
		if _, ok := hasFlag(entry, name); !ok {
			t.Fatalf("missing flag %q", name)
		}
	}
}

func TestExamplesGroundedAndFlagsExist(t *testing.T) {
	entry := indexFixtures(t).Entries[0]
	if len(entry.Examples) < 8 {
		t.Fatalf("example count = %d, want documented examples", len(entry.Examples))
	}
	joined := ""
	for _, example := range entry.Examples {
		if !strings.HasPrefix(example.Command, "gpg ") {
			t.Fatalf("example %q does not start with gpg", example.Command)
		}
		if example.Description == "" {
			t.Fatalf("example %q has no description", example.Command)
		}
		joined += example.Command + "\n"
	}
	for _, placeholder := range []string{"<file>", "<recipient>", "<key-id>"} {
		if !strings.Contains(joined, placeholder) {
			t.Fatalf("examples should use placeholder %s:\n%s", placeholder, joined)
		}
	}
	validateExampleFlags(t, entry, entry.Examples)
}

func validateExampleFlags(t *testing.T, entry spellbook.Entry, examples []spellbook.Example) {
	t.Helper()
	for _, example := range examples {
		fields := strings.Fields(example.Command)
		if len(fields) < 2 {
			t.Fatalf("example %q has no arguments", example.Command)
		}
		for _, token := range fields[1:] {
			switch {
			case strings.HasPrefix(token, "--"):
				name := strings.TrimPrefix(token, "--")
				if idx := strings.IndexByte(name, '='); idx >= 0 {
					name = name[:idx]
				}
				if _, ok := hasFlag(entry, name); !ok {
					t.Fatalf("example %q uses unknown long flag %q", example.Command, name)
				}
			case strings.HasPrefix(token, "-") && len(token) > 1:
				for _, r := range strings.TrimPrefix(token, "-") {
					if !hasShortOrName(entry, string(r)) {
						t.Fatalf("example %q uses unknown short flag %q", example.Command, string(r))
					}
				}
			}
		}
	}
}

func hasShortOrName(entry spellbook.Entry, token string) bool {
	for _, flag := range entry.Flags {
		if flag.Name == token || flag.Short == token {
			return true
		}
	}
	return false
}

func TestFixturesSanitized(t *testing.T) {
	for _, name := range []string{"meta.json", "help.json", "examples.json", "man.txt", "dump-options.txt"} {
		data, err := os.ReadFile(filepath.Join("fixtures", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if bytes.Contains(data, []byte("\r")) {
			t.Fatalf("%s contains CR characters", name)
		}
		for _, b := range data {
			if b > 127 || (b < 32 && b != '\n') {
				t.Fatalf("%s contains non-ASCII or control byte %d", name, b)
			}
		}
	}
	help, err := os.ReadFile(filepath.Join("fixtures", "help.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(help, []byte("Home:")) {
		t.Fatal("help fixture still contains a GNUPGHOME path")
	}
}

func TestDumpOptionsCoverage(t *testing.T) {
	entry := indexFixtures(t).Entries[0]
	data, err := os.ReadFile(filepath.Join("fixtures", "dump-options.txt"))
	if err != nil {
		t.Fatalf("read dump-options: %v", err)
	}
	dump := make(map[string]bool)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "--") {
			dump[strings.TrimPrefix(line, "--")] = true
		}
	}
	if len(dump) < 400 {
		t.Fatalf("dump-options has only %d options", len(dump))
	}
	for _, name := range []string{"command-fd", "status-fd", "s2k-digest-algo", "sig-notation", "trust-model", "export-options", "import-filter"} {
		if !dump[name] {
			t.Fatalf("dump-options fixture is missing %q", name)
		}
		if _, ok := hasFlag(entry, name); !ok {
			t.Fatalf("indexed entry is missing documented dump option %q", name)
		}
	}
}

func TestParseManFlags(t *testing.T) {
	text := "COMMANDS\n" +
		"       --encrypt\n" +
		"       -e     Encrypt data to one or more public keys.\n\n" +
		"       --recipient name\n" +
		"       -r     Encrypt for user id name.\n" +
		"              The option --default-recipient is the fallback.\n\n" +
		"       --clear-sign\n" +
		"       --clearsign\n" +
		"              Make a cleartext signature that is readable without\n" +
		"              any special software.\n\n" +
		"       --default-key name\n" +
		"              Use name as the default key for the\n" +
		"              --default-\n" +
		"              recipient handling.\n\n" +
		"OPTIONS\n" +
		"       --yes  Assume \"yes\" on most questions.\n" +
		"       --pgp7 Set up options to be PGP 7 compliant.\n\n" +
		"EXAMPLES\n" +
		"       gpg -se -r <recipient> <file>\n"
	flags := parseManFlags(text)
	if len(flags) != 7 {
		t.Fatalf("parsed %d flags, want 7: %+v", len(flags), flags)
	}
	byName := make(map[string]spellbook.Flag, len(flags))
	for _, flag := range flags {
		byName[flag.Name] = flag
	}
	if f := byName["encrypt"]; f.Short != "e" || !strings.Contains(f.Description, "Encrypt data") {
		t.Fatalf("encrypt parsed wrong: %+v", f)
	}
	if f := byName["recipient"]; f.Short != "r" || !strings.Contains(f.Description, "Encrypt for user id name") {
		t.Fatalf("recipient parsed wrong: %+v", f)
	}
	if _, ok := byName["r"]; ok {
		t.Fatal("short alias r was emitted as a separate flag")
	}
	for _, name := range []string{"clear-sign", "clearsign"} {
		f := byName[name]
		if f.Description == "" || !strings.Contains(f.Description, "Make a cleartext signature") {
			t.Fatalf("%s parsed wrong: %+v", name, f)
		}
	}
	if f := byName["default-key"]; !strings.Contains(f.Description, "default-recipient") {
		t.Fatalf("default-key description hyphenation wrong: %q", f.Description)
	}
	if f := byName["yes"]; !strings.Contains(f.Description, "Assume") {
		t.Fatalf("yes flag parsed wrong: %+v", f)
	}
	if f := byName["pgp7"]; !strings.Contains(f.Description, "PGP 7 compliant") {
		t.Fatalf("pgp7 flag parsed wrong: %+v", f)
	}
	if flags[0].Name != "encrypt" {
		t.Fatalf("first flag = %q, want encrypt", flags[0].Name)
	}
}

func TestParseHelp(t *testing.T) {
	text := "gpg (GnuPG) 2.4.4\n" +
		"Syntax: gpg [options] [files]\n" +
		"Sign, check, encrypt or decrypt\n\n" +
		"Commands:\n" +
		" -s, --sign                         make a signature\n" +
		"     --verify                       verify a signature\n" +
		"     --tofu-policy VALUE            set the TOFU policy for a key\n\n" +
		"Options controlling the output:\n" +
		" -a, --armor                        create ascii armored output\n" +
		" -z N                               set compress level to N\n\n" +
		"Examples:\n" +
		" -se -r Bob [file]          sign and encrypt for user Bob\n"
	help := parseHelp(text)
	if help.synopsis != "gpg [options] [files]" || len(help.usage) != 1 {
		t.Fatalf("usage parsed wrong: %q %v", help.synopsis, help.usage)
	}
	if len(help.flags) != 5 {
		t.Fatalf("parsed %d help flags, want 5: %+v", len(help.flags), help.flags)
	}
	if help.flags[0].Name != "sign" || help.flags[0].Short != "s" || help.flags[0].Description != "make a signature" {
		t.Fatalf("sign flag parsed wrong: %+v", help.flags[0])
	}
	if help.flags[1].Name != "verify" {
		t.Fatalf("verify flag parsed wrong: %+v", help.flags[1])
	}
	if help.flags[2].Name != "tofu-policy" || help.flags[2].Type != "VALUE" {
		t.Fatalf("tofu-policy flag parsed wrong: %+v", help.flags[2])
	}
	if help.flags[3].Name != "armor" || help.flags[3].Short != "a" {
		t.Fatalf("armor flag parsed wrong: %+v", help.flags[3])
	}
	if help.flags[4].Name != "compress-level" && help.flags[4].Name != "z" {
		t.Fatalf("compress level flag parsed wrong: %+v", help.flags[4])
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

// containsWord reports whether the space separated keyword string contains
// the given word.
func containsWord(s, word string) bool {
	for _, field := range strings.Fields(s) {
		if field == word {
			return true
		}
	}
	return false
}
