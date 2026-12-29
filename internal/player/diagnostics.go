package player

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/titarch/kaeporal/internal/manifest"
)

func (l Layout) Diagnostics() string { return filepath.Join(l.Tools(), "diagnostics", exe("zootr")) }
func (l Layout) DiagnosticsConfig() string {
	return filepath.Join(l.Tools(), "diagnostics", "config.json")
}

func matchesDigest(path, want string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && strings.EqualFold(fmt.Sprintf("%x", h.Sum(nil)), want)
}

// The player CLI owns AP history. Only use the matching developer binary for live commands.
func (r *runner) prepareDiagnostics(ctx context.Context, v manifest.Versions) error {
	r.splitCLI = splitCLI(v.Zootr.Version)
	if !r.splitCLI {
		return nil
	}
	if v.Diagnostics == nil || v.Diagnostics.Version != v.Zootr.Version {
		return fmt.Errorf("missing matching diagnostics for zootr %s", v.Zootr.Version)
	}
	asset, err := v.Diagnostics.For(runtime.GOOS)
	if err != nil {
		return err
	}
	if asset.Exe != "" {
		return fmt.Errorf("expected a standalone diagnostics executable")
	}
	path := r.Layout.Diagnostics()
	if !matchesDigest(path, asset.SHA256) {
		r.say("getting diagnostics for zootr %s", v.Zootr.Version)
		if err := r.tool(ctx, *v.Diagnostics, path); err != nil {
			return err
		}
	}
	out, err := r.zootr(ctx, "--version")
	if err != nil || strings.TrimSpace(string(out)) != "zootr-cli "+strings.TrimPrefix(v.Zootr.Version, "v") {
		return fmt.Errorf("expected diagnostics for %s, got %q", v.Zootr.Version, out)
	}
	for _, args := range [][]string{{"dev", "state"}, {"dev", "here"}, {"dev", "teleport"}, {"dev", "time"}, {"flagmap", "live"}, {"give"}, {"set"}} {
		if out, err := r.zootr(ctx, append(args, "--help")...); err != nil {
			return fmt.Errorf("missing diagnostics command %v: %w (%s)", args, err, out)
		}
	}
	return nil
}
