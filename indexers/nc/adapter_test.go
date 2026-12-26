package nc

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
	if res.Tool.ID != "nc" || res.Tool.Name != "nc" {
		t.Fatalf("unexpected tool metadata: %+v", res.Tool)
	}
	if res.Tool.Version != "1.226" {
		t.Fatalf("version = %q, want 1.226", res.Tool.Version)
	}
	if res.Tool.SourceKind != "manpage" {
		t.Fatalf("source kind = %q, want manpage", res.Tool.SourceKind)
	}
	if !strings.Contains(res.Tool.SourceRef, "1.226") || res.Tool.AdapterVersion == "" || res.Tool.Summary == "" {
		t.Fatalf("incomplete tool metadata: %+v", res.Tool)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("entry count = %d, want exactly 1 root entry", len(res.Entries))
	}
	entry := res.Entries[0]
	if err := entry.Validate(); err != nil {
		t.Fatalf("entry %q: %v", entry.ID, err)
	}
	if entry.ID != "nc" || len(entry.Path) != 0 {
		t.Fatalf("root entry id=%q path=%v", entry.ID, entry.Path)
	}
	if entry.Summary != "Arbitrary TCP and UDP connections and listens" {
		t.Fatalf("summary = %q", entry.Summary)
	}
	for _, want := range []string{"netcat", "tcp", "udp", "unix", "socket", "connect", "listen", "scan", "port", "proxy"} {
		if !strings.Contains(" "+entry.Intent+" ", " "+want+" ") {
			t.Fatalf("intent %q missing %q", entry.Intent, want)
		}
	}
	if len(entry.RiskHints) != 0 {
		t.Fatalf("risk hints = %v, want none", entry.RiskHints)
	}
	if !strings.HasPrefix(entry.Synopsis, "nc [-46CDdFhklNnrStUuvZz]") {
		t.Fatalf("synopsis = %q", entry.Synopsis)
	}
	if !strings.HasSuffix(entry.Synopsis, "[destination] [port]") {
		t.Fatalf("synopsis missing destination/port: %q", entry.Synopsis)
	}
	if len(entry.Usage) != 1 {
		t.Fatalf("usage = %v, want one logical usage line", entry.Usage)
	}
	if len(entry.Flags) != 35 {
		t.Fatalf("flag count = %d, want 35 nc options", len(entry.Flags))
	}
	if len(entry.Args) != 2 {
		t.Fatalf("args = %+v, want destination and port", entry.Args)
	}
	if entry.Args[0].Name != "destination" || entry.Args[0].Required {
		t.Fatalf("destination arg = %+v", entry.Args[0])
	}
	if entry.Args[1].Name != "port" || entry.Args[1].Required {
		t.Fatalf("port arg = %+v", entry.Args[1])
	}
	if len(entry.Examples) == 0 {
		t.Fatal("entry has no examples")
	}
	if !strings.Contains(entry.Explanation, "TCP") || !strings.Contains(entry.Explanation, "UDP") || !strings.Contains(entry.Explanation, "Unix-domain sockets") {
		t.Fatalf("explanation = %q", entry.Explanation)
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
	cases := []struct {
		name string
		typ  string
		desc string
	}{
		{"4", "bool", "IPv4"},
		{"6", "bool", "IPv6"},
		{"l", "bool", "Listen for an incoming connection"},
		{"p", "source_port", "Specify the source port nc should use"},
		{"s", "sourceaddr", "Set the source address to send packets from"},
		{"u", "bool", "Use UDP instead of TCP"},
		{"v", "bool", "Produce more verbose output"},
		{"w", "timeout", "timeout after timeout seconds"},
		{"k", "bool", "listen for another one"},
		{"z", "bool", "Only scan for listening daemons"},
		{"n", "bool", "Do not perform domain name resolution"},
		{"U", "bool", "Use Unix-domain sockets"},
		{"x", "proxy_address[:port]", "Connect to destination using a proxy"},
		{"X", "proxy_protocol", "Use proxy_protocol when talking to the proxy server"},
		{"p", "source_port", "source port"},
		{"I", "length", "TCP receive buffer"},
		{"i", "interval", "Sleep for interval seconds"},
		{"M", "ttl", "TTL / hop limit of outgoing packets"},
		{"T", "keyword", "traffic class value"},
		{"h", "bool", "Print out the nc help text and exit"},
	}
	for _, tc := range cases {
		flag, ok := hasFlag(entry, tc.name)
		if !ok {
			t.Fatalf("nc entry is missing flag %q", tc.name)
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
		if flag.Short != "" {
			t.Errorf("flag %q Short = %q, want empty for single-dash flag", tc.name, flag.Short)
		}
		if strings.Contains(flag.Description, "  ") {
			t.Errorf("flag %q description is not normalized: %q", tc.name, flag.Description)
		}
	}
}

func TestExamplesCoverConnectListenScan(t *testing.T) {
	entry := indexFixtures(t).Entries[0]
	var all strings.Builder
	for _, ex := range entry.Examples {
		all.WriteString(ex.Command)
		all.WriteString("\n")
	}
	text := all.String()
	for _, want := range []string{
		"nc -l 1234",
		"nc -N 127.0.0.1 1234",
		"nc -zv host.example.com 20-30",
		"nc -u host.example.com 53",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("examples missing %q:\n%s", want, text)
		}
	}
}

func TestDeterministic(t *testing.T) {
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
	text := "OpenBSD netcat (test)\n" +
		"usage: nc [-46CDdF] [-I length]\n" +
		"\t  [-p source_port] [destination] [port]\n" +
		"\tCommand Summary:\n" +
		"\t\t-4\t\tUse IPv4\n"
	usage := parseUsage(text)
	if len(usage.usage) != 1 {
		t.Fatalf("usage lines = %v", usage.usage)
	}
	want := "nc [-46CDdF] [-I length] [-p source_port] [destination] [port]"
	if usage.synopsis != want {
		t.Fatalf("synopsis = %q, want %q", usage.synopsis, want)
	}
}

func TestID(t *testing.T) {
	if got := New().ID(); got != "nc" {
		t.Errorf("ID() = %q, want nc", got)
	}
}
