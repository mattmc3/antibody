package project

import (
	"os/exec"
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
	"github.com/mattmc3/antibody/internal/gittest"
)

// Values written by git itself must read back unchanged, including ones git
// has to quote or escape.
func TestGitConfigValueRoundTrip(t *testing.T) {
	repo := gittest.New(t)
	for _, value := range []string{"^1", "*", "v1.2.3", "release/1.0", "a#b", "a;b", `a"b`, `a\b`, " lead"} {
		Expect(t, NoError(exec.Command("git", "-C", repo.Dir, "config", "antibody.tag", value).Run()), value)
		Expect(t, Equals(value, gitConfigValue(repo.Dir, "antibody", "tag")), value)
	}
}

func TestGitConfigValueMissing(t *testing.T) {
	repo := gittest.New(t)
	Expect(t, Equals("", gitConfigValue(repo.Dir, "antibody", "tag")))
	Expect(t, Equals("", gitConfigValue(t.TempDir(), "antibody", "tag")))
}

// Only the plain [antibody] section counts, and later values win.
func TestGitConfigValueSections(t *testing.T) {
	repo := gittest.New(t)
	for _, args := range [][]string{
		{"config", "antibody.other.tag", "sub"},
		{"config", "remote.origin.tag", "remote"},
		{"config", "--add", "antibody.tag", "first"},
		{"config", "--add", "antibody.tag", "second"},
	} {
		Expect(t, NoError(exec.Command("git", append([]string{"-C", repo.Dir}, args...)...).Run()))
	}
	Expect(t, Equals("second", gitConfigValue(repo.Dir, "antibody", "tag")))
}
