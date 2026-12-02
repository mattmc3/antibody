package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
	"github.com/mattmc3/antibody/internal/gittest"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	Expect(t, NoError(err))
	return string(data)
}

// A local edit that applies cleanly on top of upstream survives update.
func TestUpdateKeepsLocalEdits(t *testing.T) {
	up := gittest.New(t)
	up.WriteFile("file.txt", "one\ntwo\nthree\n")
	up.Commit("three lines")
	home := home(t)
	repo := newGitT(t, home, up.URL())
	Expect(t, NoError(repo.Download()))
	Expect(t, NoError(os.WriteFile(filepath.Join(repo.Path(), "file.txt"), []byte("local\ntwo\nthree\n"), 0o644)))
	up.WriteFile("file.txt", "one\ntwo\nupstream\n")
	newSHA := up.Commit("upstream edit")

	Expect(t, NoError(Update(home, 1)))
	Expect(t, Equals(newSHA, headCommit(t, repo)))
	Expect(t, Equals("local\ntwo\nupstream\n", readFile(t, filepath.Join(repo.Path(), "file.txt"))))
}

// A local edit that conflicts goes to the stash, never into the plugin file
// as conflict markers.
func TestUpdateKeepsConflictingEditsInStash(t *testing.T) {
	up := gittest.New(t)
	home := home(t)
	repo := newGitT(t, home, up.URL())
	Expect(t, NoError(repo.Download()))
	Expect(t, NoError(os.WriteFile(filepath.Join(repo.Path(), "file.txt"), []byte("local\n"), 0o644)))
	up.WriteFile("file.txt", "upstream\n")
	newSHA := up.Commit("upstream edit")

	out := captureLog(t)
	Expect(t, NoError(Update(home, 1)))
	Expect(t, Equals(newSHA, headCommit(t, repo)))
	Expect(t, Equals("upstream\n", readFile(t, filepath.Join(repo.Path(), "file.txt"))))
	stash, err := exec.Command("git", "-C", repo.Path(), "stash", "list").Output()
	Expect(t, NoError(err))
	Expect(t, strings.Contains(string(stash), "autostash"), string(stash))
	Expect(t, Contains(out.String(), "kept in the stash"))
}
