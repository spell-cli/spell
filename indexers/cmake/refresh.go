package cmake

import (
	"context"
	"fmt"
	"strings"
	"time"

	"spell/internal/helpadapter"
	"spell/internal/helptext"
)

// refreshTimeout bounds each capture command run by Refresh.
const refreshTimeout = 30 * time.Second

// Refresh recaptures the cmake fixtures from a local binary and rewrites the
// fixture files atomically. The binary is taken from SPELL_CMAKE_BIN when set,
// otherwise from PATH.
func (a *Adapter) Refresh(ctx context.Context, fixtureDir string, logf func(string, ...any)) error {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	bin, err := helpadapter.ResolveBinary(envBinary, toolName)
	if err != nil {
		return fmt.Errorf("resolve cmake binary: %w", err)
	}
	versionOut, err := capture(ctx, bin, []string{"--version"})
	if err != nil {
		return fmt.Errorf("capture cmake version: %w", err)
	}
	version := strings.Trim(helptext.VersionFromText(versionOut), ",;")
	if version == "" {
		return fmt.Errorf("no version number found in cmake --version output")
	}
	helpOut, err := capture(ctx, bin, []string{"--help"})
	if err != nil {
		return fmt.Errorf("capture cmake help: %w", err)
	}
	text := strings.TrimSpace(versionOut) + "\n\n" + strings.TrimSpace(helpOut) + "\n"
	texts := map[string]string{"": text}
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
		return fmt.Errorf("write cmake fixtures: %w", err)
	}
	logf("cmake: wrote root help text (version %s, %d bytes)", version, len(text))
	return nil
}

// capture runs one cmake invocation and returns sanitized combined output.
func capture(ctx context.Context, bin string, args []string) (string, error) {
	argv := make([]string, 0, len(args)+1)
	argv = append(argv, bin)
	argv = append(argv, args...)
	out, _, err := helptext.RunCommand(ctx, argv, helpadapter.CaptureEnv(), refreshTimeout)
	if err != nil {
		return "", err
	}
	out = helpadapter.SanitizeHelp(out)
	if strings.TrimSpace(out) == "" {
		return "", fmt.Errorf("no output from %s", strings.Join(argv, " "))
	}
	return out, nil
}
