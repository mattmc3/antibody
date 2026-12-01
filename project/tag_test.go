package project

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
	"github.com/mattmc3/antibody/internal/gittest"
)

func lsRemote(tags ...string) string {
	var b strings.Builder
	for _, tag := range tags {
		fmt.Fprintf(&b, "%s\trefs/tags/%s\n", strings.Repeat("a", 40), tag)
	}
	return b.String()
}

func TestPickTag(t *testing.T) {
	refs := lsRemote("v0.2.1", "v0.3.0", "v1.0.0", "v1.2.0", "v1.10.0", "v2.0.0-rc1", "nightly", "1.9.0")
	for spec, want := range map[string]string{
		"*":      "v1.10.0",
		"^1":     "v1.10.0",
		"^1.2":   "v1.10.0",
		"^1.10":  "v1.10.0",
		"^0.2":   "v0.2.1",
		"^0":     "v0.3.0",
		"^0.2.1": "v0.2.1",
	} {
		got, err := pickTag(refs, spec, "foo/bar")
		Expect(t, NoError(err), spec)
		Expect(t, Equals(want, got), spec)
	}
}

func TestPickTagPrefersVSpellingOnTie(t *testing.T) {
	for _, refs := range []string{lsRemote("1.0.0", "v1.0.0"), lsRemote("v1.0.0", "1.0.0")} {
		got, err := pickTag(refs, "*", "foo/bar")
		Expect(t, NoError(err))
		Expect(t, Equals("v1.0.0", got))
	}
}

func TestPickTagNoMatch(t *testing.T) {
	_, err := pickTag(lsRemote("v1.0.0"), "^2", "foo/bar")
	Expect(t, errors.Is(err, errNoTag))
	Expect(t, Contains(err.Error(), "no version tag matching \"^2\""))
}

func TestPickTagNoVersionTags(t *testing.T) {
	_, err := pickTag(lsRemote("nightly", "v2.0.0-rc1"), "*", "foo/bar")
	Expect(t, errors.Is(err, errNoTag))
	Expect(t, Contains(err.Error(), "has no version tags"))
}

// tagged builds an upstream with v1.0.0, v1.1.0, and v2.0.0 on main, plus
// a commit after the last tag.
func tagged(t *testing.T) (up *gittest.Repo, shas map[string]string) {
	up = gittest.New(t)
	shas = map[string]string{}
	for _, tag := range []string{"v1.0.0", "v1.1.0", "v2.0.0"} {
		up.WriteFile(tag+".txt", tag+"\n")
		shas[tag] = up.Commit(tag)
		up.Tag(tag)
	}
	up.WriteFile("after.txt", "after\n")
	shas["main"] = up.Commit("after tags")
	return up, shas
}

func TestDownloadExactTag(t *testing.T) {
	up, shas := tagged(t)
	home := home(t)
	repo := newGitT(t, home, up.URL()+" tag:v1.0.0")
	Expect(t, NoError(repo.Download()))
	Expect(t, Equals(shas["v1.0.0"], headSHA(repo.Path())))
	up.WriteFile("v1.2.0.txt", "v1.2.0\n")
	up.Commit("v1.2.0")
	up.Tag("v1.2.0")
	Expect(t, NoError(Update(home, 1)))
	Expect(t, Equals(shas["v1.0.0"], headSHA(repo.Path())))
}

func TestDownloadTagRangeFollowsUpdates(t *testing.T) {
	up, shas := tagged(t)
	home := home(t)
	repo := newGitT(t, home, up.URL()+" tag:^1")
	Expect(t, NoError(repo.Download()))
	Expect(t, Equals(shas["v1.1.0"], headSHA(repo.Path())))
	Expect(t, Equals("^1", tagSpec(repo.Path())))
	up.WriteFile("v1.2.0.txt", "v1.2.0\n")
	newSHA := up.Commit("v1.2.0")
	up.Tag("v1.2.0")
	Expect(t, NoError(Update(home, 1)))
	Expect(t, Equals(newSHA, headSHA(repo.Path())))
}

func TestUpdateTagRangeNoMatchLeavesClone(t *testing.T) {
	up, shas := tagged(t)
	home := home(t)
	repo := newGitT(t, home, up.URL()+" tag:^1")
	Expect(t, NoError(repo.Download()))
	for _, tag := range []string{"v1.0.0", "v1.1.0"} {
		Expect(t, NoError(exec.Command("git", "-C", up.Dir, "tag", "-d", tag).Run()))
	}
	Expect(t, NoError(Update(home, 1)))
	Expect(t, Equals(shas["v1.1.0"], headSHA(repo.Path())))
}

func TestDownloadTagRangeNoMatch(t *testing.T) {
	up, _ := tagged(t)
	err := newGitT(t, home(t), up.URL()+" tag:^5").Download()
	Expect(t, AnError(err))
	Expect(t, Contains(err.Error(), "no version tag matching"))
}

func TestDownloadExistingCloneSwitchesTag(t *testing.T) {
	up, shas := tagged(t)
	home := home(t)
	for _, step := range []struct{ line, want string }{
		{"", shas["main"]},
		{" tag:v1.0.0", shas["v1.0.0"]},
		{" tag:^1", shas["v1.1.0"]},
		{"", shas["main"]},
	} {
		repo := newGitT(t, home, up.URL()+step.line)
		Expect(t, NoError(repo.Download()), step.line)
		cloneSHA, err := commit(repo.Path())
		Expect(t, NoError(err))
		Expect(t, strings.HasPrefix(step.want, cloneSHA), step.line)
	}
}

// A pin replacing a tag range must stop update from moving the clone.
func TestDownloadPinAfterTagRange(t *testing.T) {
	up, shas := tagged(t)
	up.Config("uploadpack.allowAnySHA1InWant", "true")
	home := home(t)
	Expect(t, NoError(newGitT(t, home, up.URL()+" tag:^1").Download()))
	repo := newGitT(t, home, fmt.Sprintf("%s pin:%s", up.URL(), shas["v1.1.0"]))
	Expect(t, NoError(repo.Download()))
	Expect(t, Equals("", tagSpec(repo.Path())))
	up.WriteFile("v1.2.0.txt", "v1.2.0\n")
	up.Commit("v1.2.0")
	up.Tag("v1.2.0")
	Expect(t, NoError(Update(home, 1)))
	Expect(t, Equals(shas["v1.1.0"], headSHA(repo.Path())))
}

func TestDownloadMatchingTagNeedsNoGit(t *testing.T) {
	up, _ := tagged(t)
	for _, line := range []string{" tag:v1.0.0", " tag:^1"} {
		t.Run(line, func(t *testing.T) {
			repo := newGitT(t, home(t), up.URL()+line)
			Expect(t, NoError(repo.Download()))
			t.Setenv("PATH", "")
			Expect(t, NoError(repo.Download()))
		})
	}
}
