package manifest

import (
	"encoding/json"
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

func TestRoomImageMatchesZootrPin(t *testing.T) {
	pins, err := os.ReadFile("../../versions.pins.json")
	if err != nil {
		t.Fatal(err)
	}
	var v Versions
	if err := json.Unmarshal(pins, &v); err != nil {
		t.Fatal(err)
	}
	docker, err := os.ReadFile("../../host/archipelago/Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(docker), "ARG ZNX_VERSION="+v.Zootr.Version+"\n") {
		t.Errorf("host/archipelago/Dockerfile's ZNX_VERSION is not versions.pins.json's %s: the room would make games the players' zootr refuses", v.Zootr.Version)
	}
}
