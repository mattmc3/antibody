package project

import (
	"bytes"
	"log"
	"strings"
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
	"github.com/mattmc3/antibody/internal/gittest"
)

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(old) })
	return &buf
}

func TestUpdateDryRunChangesNothing(t *testing.T) {
	up := gittest.New(t)
	home := home(t)
	repo := newGitT(t, home, up.URL())
	Expect(t, NoError(repo.Download()))
	before := headCommit(t, repo)
	up.WriteFile("new.txt", "new\n")
	newSHA := up.Commit("new")

	out := captureLog(t)
	Expect(t, NoError(UpdateDryRun(home, 1)))
	Expect(t, Equals(before, headCommit(t, repo)))
	Expect(t, Contains(out.String(), "would update: "+up.URL()+" "+before[:7]+" -> "+newSHA[:7]))
}

func TestUpdateDryRunUpToDate(t *testing.T) {
	up := gittest.New(t)
	home := home(t)
	Expect(t, NoError(newGitT(t, home, up.URL()).Download()))
	out := captureLog(t)
	Expect(t, NoError(UpdateDryRun(home, 1)))
	Expect(t, !strings.Contains(out.String(), "would update"), out.String())
}

func TestUpdateDryRunTagRange(t *testing.T) {
	up, shas := tagged(t)
	home := home(t)
	repo := newGitT(t, home, up.URL()+" tag:^1")
	Expect(t, NoError(repo.Download()))
	up.WriteFile("v1.2.0.txt", "v1.2.0\n")
	up.Commit("v1.2.0")
	up.Tag("v1.2.0")

	out := captureLog(t)
	Expect(t, NoError(UpdateDryRun(home, 1)))
	Expect(t, Equals(shas["v1.1.0"], headSHA(repo.Path())))
	Expect(t, Contains(out.String(), "would update: "+up.URL()+" "+shas["v1.1.0"][:7]+" -> v1.2.0"))
}

// With min-age, a dry run reports the commit update would stop at.
func TestUpdateDryRunMinAge(t *testing.T) {
	up := gittest.New(t)
	up.WriteFile("old.txt", "old\n")
	up.CommitAt("old", daysAgo(30))
	home := home(t)
	repo := newGitT(t, home, up.URL()+" min-age:7")
	Expect(t, NoError(repo.Download()))
	before := headCommit(t, repo)
	up.WriteFile("mid.txt", "mid\n")
	mid := up.CommitAt("mid", daysAgo(10))
	up.WriteFile("new.txt", "new\n")
	up.Commit("new")

	out := captureLog(t)
	Expect(t, NoError(UpdateDryRun(home, 1)))
	Expect(t, Equals(before, headCommit(t, repo)))
	Expect(t, Contains(out.String(), "-> "+mid[:7]))
}
