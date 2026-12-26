package ssh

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
	res, err := New().Index(context.Background(), "fixtures")
	if err != nil {
		t.Fatalf("Index: %v", err)
	}
	if len(res.Entries) == 0 {
		t.Fatal("Index returned no entries")
	}
	return res
}

func hasFlag(entry spellbook.Entry, name string) (spellbook.Flag, bool) {
	for _, flag := range entry.Flags {
		if flag.Name == name {
			return flag, true
		}
	}
	return spellbook.Flag{}, false
}

func containsWord(s, word string) bool {
	for _, field := range strings.Fields(s) {
		if field == word {
			return true
		}
	}
	return false
}

func assertASCII(t *testing.T, what, text string) {
	t.Helper()
	for _, r := range text {
		if r > 127 || (r < 32 && r != '\n') {
			t.Fatalf("%s contains non ASCII rune %q in %q", what, r, text)
		}
	}
}

func TestIndex(t *testing.T) {
	res := indexFixtures(t)
	if res.Tool.ID != "ssh" || res.Tool.Name != "ssh" {
		t.Fatalf("unexpected tool metadata: %+v", res.Tool)
	}
	if res.Tool.Version != "9.6p1" {
		t.Fatalf("version = %q, want 9.6p1", res.Tool.Version)
	}
	if res.Tool.SourceKind != "manpage" {
		t.Fatalf("source kind = %q, want manpage", res.Tool.SourceKind)
	}
	if !strings.Contains(res.Tool.SourceRef, "9.6p1") || res.Tool.AdapterVersion == "" || res.Tool.Summary == "" {
		t.Fatalf("incomplete tool metadata: %+v", res.Tool)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("entry count = %d, want exactly 1 root entry", len(res.Entries))
	}
	entry := res.Entries[0]
	if err := entry.Validate(); err != nil {
		t.Fatalf("entry %q: %v", entry.ID, err)
	}
	if entry.ID != "ssh" || len(entry.Path) != 0 {
		t.Fatalf("root entry id=%q path=%v", entry.ID, entry.Path)
	}
	if entry.Summary != "OpenSSH remote login client" {
		t.Fatalf("summary = %q", entry.Summary)
	}
	for _, want := range []string{"remote", "shell", "login", "execute", "command", "tunnel", "port", "forward", "sftp", "proxy", "jump", "key", "auth"} {
		if !containsWord(entry.Intent, want) {
			t.Fatalf("intent %q missing %q", entry.Intent, want)
		}
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
	}
	if !strings.HasPrefix(entry.Synopsis, "ssh [-46AaCfGgKkMNnqsTtVvXxYy]") {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	if !strings.Contains(entry.Synopsis, "destination [command [argument ...]]") {
		t.Fatalf("synopsis missing destination/command: %q", entry.Synopsis)
	}
	if len(entry.Usage) != 2 || !strings.Contains(entry.Usage[1], "-Q query_option") {
		t.Fatalf("usage = %v", entry.Usage)
	}
	if len(entry.Flags) != 45 {
		t.Fatalf("flag count = %d, want 45 ssh options", len(entry.Flags))
	}
	if len(entry.Args) != 2 {
		t.Fatalf("args = %+v, want destination and command", entry.Args)
	}
	if entry.Args[0].Name != "destination" || !entry.Args[0].Required {
		t.Fatalf("destination arg = %+v", entry.Args[0])
	}
	if entry.Args[1].Name != "command" || entry.Args[1].Required || !entry.Args[1].Variadic {
		t.Fatalf("command arg = %+v", entry.Args[1])
	}
	if len(entry.Examples) == 0 {
		t.Fatal("entry has no examples")
	}
	assertASCII(t, "summary", entry.Summary)
	assertASCII(t, "explanation", entry.Explanation)
	assertASCII(t, "intent", entry.Intent)
	for _, flag := range entry.Flags {
		assertASCII(t, "flag "+flag.Name, flag.Description)
		assertASCII(t, "flag type "+flag.Name, flag.Type)
	}
	for _, ex := range entry.Examples {
		assertASCII(t, "example", ex.Command)
		assertASCII(t, "example description", ex.Description)
	}
}

func TestRepresentativeFlags(t *testing.T) {
	entry := indexFixtures(t).Entries[0]

	port, ok := hasFlag(entry, "p")
	if !ok {
		t.Fatal("ssh entry is missing the p flag")
	}
	if port.Short != "" || !port.SingleDash {
		t.Fatalf("p flag aliases wrong: %+v", port)
	}
	if port.Type != "port" || !strings.Contains(port.Description, "Port to connect to on the remote host") {
		t.Fatalf("p flag = %+v", port)
	}
	if strings.Contains(port.Description, "  ") {
		t.Fatalf("p flag description is not normalized: %q", port.Description)
	}

	cases := []struct {
		name string
		typ  string
		desc string
	}{
		{"4", "bool", "IPv4"},
		{"6", "bool", "IPv6"},
		{"A", "bool", "authentication agent"},
		{"B", "bind_interface", "bind_interface"},
		{"D", "[bind_address:]port", "SOCKS"},
		{"i", "identity_file", "public key authentication"},
		{"J", "destination", "jump host"},
		{"L", "[bind_address:]port:host:hostport", "local (client) host"},
		{"N", "bool", "forwarding ports"},
		{"o", "option", "configuration file"},
		{"R", "[bind_address:]port:host:hostport", "remote"},
		{"S", "ctl_path", "control socket"},
		{"T", "bool", "pseudo-terminal"},
		{"W", "host:port", "standard input and output"},
		{"w", "local_tun[:remote_tun]", "tunnel device forwarding"},
		{"X", "bool", "X11 forwarding"},
	}
	for _, tc := range cases {
		flag, ok := hasFlag(entry, tc.name)
		if !ok {
			t.Fatalf("ssh entry is missing flag %q", tc.name)
		}
		if flag.Type != tc.typ {
			t.Errorf("flag %q type = %q, want %q", tc.name, flag.Type, tc.typ)
		}
		if !strings.Contains(flag.Description, tc.desc) {
			t.Errorf("flag %q description missing %q: %q", tc.name, tc.desc, flag.Description)
		}
		if !flag.SingleDash {
			t.Errorf("flag %q SingleDash = false, want true", tc.name)
		}
	}
	if strings.Contains(entry.Flags[0].Description, "  ") {
		t.Fatalf("first flag description is not normalized: %q", entry.Flags[0].Description)
	}
	oFlag, _ := hasFlag(entry, "o")
	if strings.Contains(oFlag.Description, "AddKeysToAgent") {
		t.Fatalf("o flag description leaked the ssh_config keyword list: %q", oFlag.Description)
	}
	lFlag, _ := hasFlag(entry, "L")
	if !strings.Contains(lFlag.Description, "Forms:") || !strings.Contains(lFlag.Description, "local_socket:remote_socket") {
		t.Fatalf("L flag description missing documented forms: %q", lFlag.Description)
	}
}

func TestExamplesGrounded(t *testing.T) {
	entry := indexFixtures(t).Entries[0]
	var all strings.Builder
	for _, ex := range entry.Examples {
		all.WriteString(ex.Command)
		all.WriteString("\n")
	}
	text := all.String()
	for _, want := range []string{
		"ssh user@host.example.com",
		"ssh -f -L 6667:localhost:6667 server.example.com sleep 10",
		"ssh -o \"VerifyHostKeyDNS ask\" host.example.com",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("examples missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "shadows.cs.hut.fi") {
		t.Fatalf("examples contain a stale host from the man page: %s", text)
	}
}

func TestDeterministicAndASCII(t *testing.T) {
	first, err := json.Marshal(indexFixtures(t))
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

func TestParseUsageJoinsWrappedLines(t *testing.T) {
	text := "OpenSSH_9.6p1\n\nusage: ssh [-46Aa] [-B bind_interface]\n" +
		"           [-p port] destination [command [argument ...]]\n" +
		"       ssh [-Q query_option]\n"
	usage := parseUsage(text)
	if len(usage.usage) != 2 {
		t.Fatalf("usage lines = %v", usage.usage)
	}
	if usage.synopsis != "ssh [-46Aa] [-B bind_interface] [-p port] destination [command [argument ...]]" {
		t.Fatalf("synopsis = %q", usage.synopsis)
	}
	if usage.usage[1] != "ssh [-Q query_option]" {
		t.Fatalf("second usage = %q", usage.usage[1])
	}
}

func TestJoinWrappedRepairsHyphenation(t *testing.T) {
	got := joinWrapped([]string{"destina-", "tion host.  This is", "a test."})
	if got != "destination host. This is a test." {
		t.Fatalf("joinWrapped = %q", got)
	}
}

func TestID(t *testing.T) {
	if got := New().ID(); got != "ssh" {
		t.Errorf("ID() = %q, want ssh", got)
	}
}
