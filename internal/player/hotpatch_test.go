package player

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sitesFixture = `[[site]]
name = "frame.stepDivide"
doc = "x"
args = ["s8:f32:out", "s1:f32:in"]

[[site]]
name = "frame.stepProbe"
args = ["x19:ptr:what"]

[[site]]
name = "frame.globalStepDivide"
args = ["s0"]
`

const locsFixture = `[[site]]
name = "frame.stepDivide"
function = "f_80706be0"
offset = 0xe4

[[site]]
name = "frame.stepProbe"
function = "f_80706be0"
offset = 0xe4

[[site]]
name = "frame.globalStepDivide"
function = "f_83b6ea90"
`

func fixture(t *testing.T, sites string) (src, tree string) {
	t.Helper()
	dir := t.TempDir()
	src = filepath.Join(dir, "cache")
	os.MkdirAll(filepath.Join(src, filepath.Dir(gameSites)), 0o755)
	os.WriteFile(filepath.Join(src, "game/sites/sites.toml"), []byte(sites), 0o644)
	os.WriteFile(filepath.Join(src, gameSites), []byte(locsFixture), 0o644)
	os.WriteFile(filepath.Join(src, "VERSION"), []byte("nightly\n"), 0o644)
	tree = filepath.Join(dir, "tree")
	if err := linkTree(src, tree); err != nil {
		t.Fatal(err)
	}
	return src, tree
}

func TestOptionalFrameSites(t *testing.T) {
	src, tree := fixture(t, sitesFixture)
	changed, err := optionalFrameSites(tree)
	if err != nil || !changed {
		t.Fatalf("changed %v, %v", changed, err)
	}
	s, _ := os.ReadFile(filepath.Join(tree, "game/sites/sites.toml"))
	l, _ := os.ReadFile(filepath.Join(tree, gameSites))
	if strings.Count(string(s), "require = false") != 2 {
		t.Errorf("sites.toml:\n%s", s)
	}
	if strings.Contains(string(l), "frame.stepDivide") || strings.Contains(string(l), "frame.stepProbe") || !strings.Contains(string(l), "frame.globalStepDivide") {
		t.Errorf("locations.toml:\n%s", l)
	}
	if orig, _ := os.ReadFile(filepath.Join(src, "game/sites/sites.toml")); string(orig) != sitesFixture {
		t.Error("the builder's cache was changed through the hard link")
	}
	if again, _ := optionalFrameSites(tree); again {
		t.Error("applied twice")
	}
}

func TestOptionalFrameSitesRetiresWhenFixedUpstream(t *testing.T) {
	fixed := strings.Replace(sitesFixture, `args = ["x19:ptr:what"]`, "args = [\"x19:ptr:what\"]\nrequire = false", 1)
	_, tree := fixture(t, fixed)
	if changed, err := optionalFrameSites(tree); changed || err != nil {
		t.Errorf("patched an upstream-fixed tree: %v %v", changed, err)
	}
}

func TestCarriedTree(t *testing.T) {
	dir := t.TempDir()
	mk := func(hash, version string, complete bool) {
		d := filepath.Join(dir, "sources", hash)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "VERSION"), []byte(version+"\n"), 0o644)
		if complete {
			os.WriteFile(filepath.Join(d, ".complete"), nil, 0o644)
		}
	}
	mk("old", "nightly-1", true)
	mk("new", "nightly-2", true)
	mk("half.part-9", "nightly-3", false)
	if got, err := carriedTree(dir, "nightly-1"); err != nil || filepath.Base(got) != "old" {
		t.Errorf("rolled-back pin: got %q %v", got, err)
	}
	if _, err := carriedTree(dir, "nightly-3"); err == nil {
		t.Error("took an incomplete unpack")
	}
	if _, err := carriedTree(t.TempDir(), "nightly-1"); err == nil {
		t.Error("found a tree in an empty cache")
	}
}

func TestOptionalFrameSitesRetiresWhenFileMoved(t *testing.T) {
	_, tree := fixture(t, sitesFixture)
	os.Remove(filepath.Join(tree, gameSites))
	if changed, err := optionalFrameSites(tree); changed || err != nil {
		t.Errorf("moved locations.toml: %v %v", changed, err)
	}
}

func TestReplaceFileKeepsHardLinkedOriginal(t *testing.T) {
	src, tree := fixture(t, sitesFixture)
	os.Link(filepath.Join(src, "VERSION"), filepath.Join(tree, "game/sites/.kaeporal-x"))
	if err := replaceFile(filepath.Join(tree, "game/sites/sites.toml"), []byte("new")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(src, "VERSION")); string(b) != "nightly\n" {
		t.Errorf("a hard-linked file changed: %q", b)
	}
}
