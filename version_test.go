package urlmetadata

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The release workflow tags Version and takes the notes from its CHANGELOG section, so a version
// bump without a matching CHANGELOG entry fails here before it reaches main.
func TestVersionHasChangelogEntry(t *testing.T) {
	if !regexp.MustCompile(`^v\d+\.\d+\.\d+`).MatchString(Version) {
		t.Fatalf("Version %q is not semver with a v prefix", Version)
	}
	b, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	head := "## [" + strings.TrimPrefix(Version, "v") + "]"
	if !strings.Contains(string(b), head) {
		t.Errorf("CHANGELOG.md has no %q section", head)
	}
}
