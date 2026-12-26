package tcpdump

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"spell/internal/helpadapter"
	"spell/internal/helptext"
)

// refreshTimeout bounds each capture command run by Refresh.
const refreshTimeout = 30 * time.Second

// Refresh recaptures the tcpdump fixtures from a local binary and man page and
// rewrites the fixture files atomically. The binary is taken from
// SPELL_TCPDUMP_BIN when set, otherwise from PATH. The man page is read through
// the local man command with ASCII output settings.
func (a *Adapter) Refresh(ctx context.Context, fixtureDir string, logf func(string, ...any)) error {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	bin, err := helpadapter.ResolveBinary(envBinary, toolName)
	if err != nil {
		return fmt.Errorf("resolve tcpdump binary: %w", err)
	}
	versionOut, err := captureCommand(ctx, []string{bin, "--version"}, helpadapter.CaptureEnv())
	if err != nil {
		return fmt.Errorf("capture tcpdump version: %w", err)
	}
	version := strings.Trim(helptext.VersionFromText(versionOut), ",;")
	if version == "" {
		return fmt.Errorf("no version number found in tcpdump --version output")
	}
	helpOut, err := captureCommand(ctx, []string{bin, "--help"}, helpadapter.CaptureEnv())
	if err != nil {
		return fmt.Errorf("capture tcpdump help: %w", err)
	}
	manOut, err := captureCommand(ctx, []string{"man", "--no-hyphenation", "--no-justification", "tcpdump"}, manEnv())
	if err != nil {
		return fmt.Errorf("capture tcpdump man page: %w", err)
	}
	texts := map[string]string{"": helpOut}
	meta := metaFile{
		ID:             toolID,
		Name:           toolName,
		Summary:        toolSummary,
		Version:        version,
		SourceKind:     sourceKind,
		SourceRef:      sourceRef,
		AdapterVersion: adapterVersion,
	}
	if err := helpadapter.WriteFixtures(fixtureDir, meta, texts); err != nil {
		return fmt.Errorf("write tcpdump fixtures: %w", err)
	}
	if err := helpadapter.WriteFileAtomic(filepath.Join(fixtureDir, "man.txt"), []byte(manOut+"\n")); err != nil {
		return fmt.Errorf("write tcpdump man fixture: %w", err)
	}
	logf("tcpdump: wrote root help and man fixtures (version %s, %d help bytes, %d man bytes)", version, len(helpOut), len(manOut))
	return nil
}

// manEnv returns a capture environment that forces ASCII, non-interactive man
// output without hyphenation or color.
func manEnv() []string {
	return append(helpadapter.CaptureEnv(),
		"LC_ALL=C",
		"LANG=C",
		"MANWIDTH=100",
		"MANPAGER=cat",
		"PAGER=cat",
		"GROFF_NO_SGR=1",
	)
}

// captureCommand runs one command and returns sanitized combined output.
func captureCommand(ctx context.Context, argv []string, env []string) (string, error) {
	if _, err := exec.LookPath(argv[0]); err != nil {
		return "", err
	}
	out, _, err := helptext.RunCommand(ctx, argv, env, refreshTimeout)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(helpadapter.SanitizeHelp(out))
	if out == "" {
		return "", fmt.Errorf("no output from %s", strings.Join(argv, " "))
	}
	return out, nil
}
