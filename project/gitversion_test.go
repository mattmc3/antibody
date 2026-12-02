package project

import (
	"os"
	"path/filepath"
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
	"github.com/mattmc3/antibody/internal/gittest"
)

func TestParseGitVersion(t *testing.T) {
	for out, want := range map[string]bool{
		"git version 2.56.1\n":               true,
		"git version 2.29.0":                 true,
		"git version 2.29.0.windows.1":       true,
		"git version 2.39.5 (Apple Git-154)": true,
		"git version 3.0.0":                  true,
		"git version 2.28.2":                 false,
		"git version 2.17.1":                 false,
		"git version 1.99.0":                 false,
		"not git":                            false,
		"":                                   false,
	} {
		_, ok := parseGitVersion(out)
		Expect(t, Equals(want, ok), out)
	}
}

// fakeGit puts a git on PATH that reports the given version and fails
// everything else.
func fakeGit(t *testing.T, version string) {
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'git version " + version + "'; exit 0; fi\nexit 1\n"
	Expect(t, NoError(os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755)))
	t.Setenv("PATH", dir)
}

func TestDownloadRejectsOldGit(t *testing.T) {
	up := gittest.New(t)
	repo := newGitT(t, home(t), up.URL())
	fakeGit(t, "2.25.1")
	err := repo.Download()
	Expect(t, AnError(err))
	Expect(t, Contains(err.Error(), "antibody needs git 2.29 or newer, found 2.25.1"))
}

func TestUpdateRejectsOldGit(t *testing.T) {
	up := gittest.New(t)
	home := home(t)
	Expect(t, NoError(newGitT(t, home, up.URL()).Download()))
	fakeGit(t, "2.25.1")
	err := Update(home, 1)
	Expect(t, AnError(err))
	Expect(t, Contains(err.Error(), "needs git 2.29 or newer"))
}
