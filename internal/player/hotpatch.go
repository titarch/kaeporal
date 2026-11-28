package player

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// A hotpatch edits data in Longshot's tree (the sources a release builder carries) to work around a known issue. Each
// one checks whether it is still needed, so an upstream fix retires it.
type hotpatch struct {
	name  string
	apply func(tree string) (bool, error)
}

var hotpatches = []hotpatch{
	{"optional frame-time sites (zootr-nx hooks f_80706be0's entry)", optionalFrameSites},
}

// hotpatchSet names the hotpatches this kaeporal applies: a tree or a build made with another set is out of date.
func hotpatchSet() string {
	names := make([]string, len(hotpatches))
	for i, h := range hotpatches {
		names[i] = h.name
	}
	return strings.Join(names, ";")
}

const gameSites = "game/sites/e0f3ccfaf50065ae4ea01eb5aeb13b1a45da3348/locations.toml"

var frameSites = []string{"frame.stepDivide", "frame.stepProbe"}

func siteBlock(_, name string) *regexp.Regexp {
	return regexp.MustCompile(`\[\[site\]\]\nname = "` + regexp.QuoteMeta(name) + `"\n(?:[^\[]|\[[^\[])*`)
}

// optionalFrameSites: zootr-nx's patch makes these two sites unplaceable. Marked optional and not located, the
// builder leaves them out and the game keeps its own frame step (host/nn_vi.c).
func optionalFrameSites(tree string) (bool, error) {
	sp, lp := filepath.Join(tree, "game/sites/sites.toml"), filepath.Join(tree, gameSites)
	sites, err := os.ReadFile(sp)
	if errors.Is(err, fs.ErrNotExist) {
		// (upstream moved the file: nothing this hotpatch knows to change)
		return false, nil
	} else if err != nil {
		return false, err
	}
	locs, err := os.ReadFile(lp)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	s, l, changed := string(sites), string(locs), false
	for _, n := range frameSites {
		def := siteBlock(s, n).FindString(s)
		if def == "" {
			// (upstream renamed or removed it: nothing to work around)
			return false, nil
		}
		if strings.Contains(def, "require = false") {
			// (upstream made it optional: its own placement decides now)
			return false, nil
		}
		s = strings.Replace(s, def, strings.TrimRight(def, "\n")+"\nrequire = false\n\n", 1)
		if loc := siteBlock(l, n).FindString(l); loc != "" {
			l = strings.Replace(l, loc, "", 1)
		}
		changed = true
	}
	if !changed {
		return false, nil
	}
	if err := replaceFile(sp, []byte(s)); err != nil {
		return false, err
	}
	return true, replaceFile(lp, []byte(l))
}

// replaceFile writes a new file in place of p: the tree is hard-linked to the builder's cache, so p's own inode must
// not be written.
func replaceFile(p string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(p), ".kaeporal-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	if err := os.Remove(p); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

// linkTree mirrors src into dst with hard links, copying a file where a link fails (another volume).
func linkTree(src, dst string) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		out := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(out, 0o755)
		case d.Type()&fs.ModeSymlink != 0:
			t, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(t, out)
		}
		if os.Link(p, out) == nil {
			return nil
		}
		return copyMode(p, out)
	})
}

func copyMode(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, st.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// carriedTree is the builder's fully unpacked tree (its .complete marker) of release version, in its cache.
func carriedTree(cache, version string) (string, error) {
	dirs, _ := filepath.Glob(filepath.Join(cache, "sources", "*", "VERSION"))
	for _, v := range dirs {
		dir := filepath.Dir(v)
		b, err := os.ReadFile(v)
		if err != nil || strings.TrimSpace(string(b)) != version {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, ".complete")); err == nil {
			return dir, nil
		}
	}
	return "", fmt.Errorf("no complete unpacked Longshot %s tree in %s", version, cache)
}
