package manifest

// The release build, the same in .github/workflows/release.yml and in `kaeporal versions`' local check: two builds
// with these give the same bytes, so the host can sign only what they built themselves.
const (
	ReleaseGo    = "1.27.4"
	ReleaseFlags = "-trimpath -buildvcs=false"
)

// ReleaseLdflags is the -ldflags value for version.
func ReleaseLdflags(version string) string { return "-s -w -X main.version=" + version }
