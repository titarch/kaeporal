package manifest

import (
	"os"
	"strings"
	"testing"
)

func TestWorkflowMatchesReleaseBuild(t *testing.T) {
	b, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	w := string(b)
	for _, want := range []string{`go-version: "` + ReleaseGo + `"`, "go build " + ReleaseFlags, `-ldflags "-s -w -X main.version=$version"`} {
		if !strings.Contains(w, want) {
			t.Errorf("release.yml lacks %q: the local check would not rebuild the same bytes", want)
		}
	}
}
