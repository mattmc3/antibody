package project

import (
	"fmt"
	"os"
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
	"github.com/mattmc3/antibody/internal/gittest"
)

// twoCommits returns an upstream with an older commit behind its HEAD, the
// usual target for a pin a depth-1 clone does not have.
func twoCommits(up *gittest.Repo) (oldSHA string) {
	up.Config("uploadpack.allowAnySHA1InWant", "true")
	up.Config("uploadpack.allowFilter", "true")
	oldSHA = up.HEAD()
	up.WriteFile("new.txt", "new\n")
	up.Commit("second")
	return oldSHA
}

func TestDownloadShortPin(t *testing.T) {
	up := gittest.New(t)
	oldSHA := twoCommits(up)
	home := home(t)
	repo := newGitT(t, home, fmt.Sprintf("%s pin:%s", up.URL(), oldSHA[:7]))
	Expect(t, NoError(repo.Download()))
	Expect(t, Equals(oldSHA, headSHA(repo.Path())))
	Expect(t, NoError(Update(home, 1)))
	Expect(t, Equals(oldSHA, headSHA(repo.Path())))
}

func TestDownloadShortPinOnExistingClone(t *testing.T) {
	up := gittest.New(t)
	oldSHA := twoCommits(up)
	home := home(t)
	Expect(t, NoError(newGitT(t, home, up.URL()).Download()))
	repo := newGitT(t, home, fmt.Sprintf("%s pin:%s", up.URL(), oldSHA[:7]))
	Expect(t, NoError(repo.Download()))
	Expect(t, Equals(oldSHA, headSHA(repo.Path())))
}

func TestDownloadShortPinNeedsNoGit(t *testing.T) {
	up := gittest.New(t)
	oldSHA := twoCommits(up)
	repo := newGitT(t, home(t), fmt.Sprintf("%s pin:%s", up.URL(), oldSHA[:7]))
	Expect(t, NoError(repo.Download()))
	t.Setenv("PATH", "")
	Expect(t, NoError(repo.Download()))
}

func TestDownloadUnknownShortPinCleansUp(t *testing.T) {
	up := gittest.New(t)
	twoCommits(up)
	repo := newGitT(t, home(t), up.URL()+" pin:0000000")
	err := repo.Download()
	Expect(t, AnError(err))
	Expect(t, Contains(err.Error(), "pin commit '0000000' not found"))
	_, statErr := os.Stat(repo.Path())
	Expect(t, os.IsNotExist(statErr))
}

func TestDownloadSHA256Pin(t *testing.T) {
	up := gittest.NewSHA256(t)
	oldSHA := twoCommits(up)
	Expect(t, Equals(64, len(oldSHA)))
	for _, pin := range []string{oldSHA, oldSHA[:7]} {
		t.Run(fmt.Sprint(len(pin)), func(t *testing.T) {
			home := home(t)
			repo := newGitT(t, home, fmt.Sprintf("%s pin:%s", up.URL(), pin))
			Expect(t, NoError(repo.Download()))
			Expect(t, Equals(oldSHA, headSHA(repo.Path())))
			Expect(t, NoError(Update(home, 1)))
			Expect(t, Equals(oldSHA, headSHA(repo.Path())))
		})
	}
}
