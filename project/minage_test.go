package project

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	. "github.com/mattmc3/antibody/internal/expect"
	"github.com/mattmc3/antibody/internal/gittest"
)

func daysAgo(n int) time.Time {
	return time.Now().Add(-time.Duration(n) * 24 * time.Hour)
}

// aged builds an upstream whose commits sit 30 days, 10 days, and zero
// days old, so min-age:7 picks the 10-day commit.
func aged(t *testing.T) (*gittest.Repo, map[string]string) {
	up := gittest.New(t)
	shas := map[string]string{}
	for _, c := range []struct {
		name string
		age  int
	}{{"old", 30}, {"mid", 10}, {"new", 0}} {
		up.WriteFile(c.name+".txt", c.name+"\n")
		shas[c.name] = up.CommitAt(c.name, daysAgo(c.age))
	}
	return up, shas
}

func TestDownloadMinAge(t *testing.T) {
	up, shas := aged(t)
	repo := newGitT(t, home(t), up.URL()+" min-age:7")
	Expect(t, NoError(repo.Download()))
	Expect(t, Equals(shas["mid"], headCommit(t, repo)))
}

// With nothing old enough, the bundle still installs at its latest commit.
func TestDownloadMinAgeNothingOldEnough(t *testing.T) {
	up := gittest.New(t)
	latest := up.HEAD()
	repo := newGitT(t, home(t), up.URL()+" min-age:7")
	Expect(t, NoError(repo.Download()))
	Expect(t, Equals(latest, headCommit(t, repo)))
}

func TestUpdateMinAge(t *testing.T) {
	up := gittest.New(t)
	up.WriteFile("old.txt", "old\n")
	up.CommitAt("old", daysAgo(30))
	home := home(t)
	repo := newGitT(t, home, up.URL()+" min-age:7")
	Expect(t, NoError(repo.Download()))
	up.WriteFile("mid.txt", "mid\n")
	mid := up.CommitAt("mid", daysAgo(10))
	up.WriteFile("new.txt", "new\n")
	up.Commit("new")
	Expect(t, NoError(Update(home, 1)))
	Expect(t, Equals(mid, headCommit(t, repo)))
}

func TestUpdateMinAgeSkipsWhenNothingOldEnough(t *testing.T) {
	up := gittest.New(t)
	home := home(t)
	repo := newGitT(t, home, up.URL()+" min-age:7")
	Expect(t, NoError(repo.Download()))
	before := headCommit(t, repo)
	up.WriteFile("new.txt", "new\n")
	up.Commit("new")
	Expect(t, NoError(Update(home, 1)))
	Expect(t, Equals(before, headCommit(t, repo)))
}

func TestDownloadMinAgeConfigDefault(t *testing.T) {
	useConfig(t, "[bundle]\nmin-age = 7\n")
	up, shas := aged(t)
	repo := newGitT(t, home(t), up.URL())
	Expect(t, NoError(repo.Download()))
	Expect(t, Equals(shas["mid"], headCommit(t, repo)))
}

func TestDownloadMinAgeZeroOverridesDefault(t *testing.T) {
	useConfig(t, "[bundle]\nmin-age = 7\n")
	up, shas := aged(t)
	repo := newGitT(t, home(t), up.URL()+" min-age:0")
	Expect(t, NoError(repo.Download()))
	Expect(t, Equals(shas["new"], headCommit(t, repo)))
}

func TestDownloadPinIgnoresMinAge(t *testing.T) {
	up, shas := aged(t)
	up.Config("uploadpack.allowAnySHA1InWant", "true")
	repo := newGitT(t, home(t), up.URL()+" min-age:7 pin:"+shas["old"])
	Expect(t, NoError(repo.Download()))
	Expect(t, Equals(shas["old"], headSHA(repo.Path())))
}

// The line's min-age is recorded in the clone, so update honors it, and
// dropping it from the line lets update reach the latest commit again.
func TestUpdateFollowsMinAgeLineChanges(t *testing.T) {
	up, shas := aged(t)
	home := home(t)
	Expect(t, NoError(newGitT(t, home, up.URL()+" min-age:7").Download()))
	repo := newGitT(t, home, up.URL())
	Expect(t, NoError(repo.Download()))
	Expect(t, Equals(shas["mid"], headCommit(t, repo)))
	Expect(t, NoError(Update(home, 1)))
	Expect(t, Equals(shas["new"], headCommit(t, repo)))
}

func TestDownloadMinAgeNeedsNoGit(t *testing.T) {
	up, _ := aged(t)
	repo := newGitT(t, home(t), up.URL()+" min-age:7")
	Expect(t, NoError(repo.Download()))
	t.Setenv("PATH", "")
	Expect(t, NoError(repo.Download()))
}

func headCommit(t *testing.T, repo Project) string {
	t.Helper()
	out, err := exec.Command("git", "-C", repo.Path(), "rev-parse", "HEAD").Output()
	Expect(t, NoError(err))
	return strings.TrimSpace(string(out))
}
