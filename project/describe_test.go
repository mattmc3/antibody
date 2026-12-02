package project

import (
	"fmt"
	"path/filepath"
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
	"github.com/mattmc3/antibody/internal/gittest"
)

func describeOne(t *testing.T, home string) Info {
	t.Helper()
	infos, err := Describe(home)
	Expect(t, NoError(err))
	Expect(t, Equals(1, len(infos)))
	return infos[0]
}

func TestDescribePlainClone(t *testing.T) {
	up := gittest.New(t)
	home := home(t)
	repo := newGitT(t, home, up.URL())
	Expect(t, NoError(repo.Download()))
	info := describeOne(t, home)
	Expect(t, Equals(filepath.Base(filepath.Dir(up.Dir))+"/"+filepath.Base(up.Dir), info.Repo))
	Expect(t, Equals(up.URL(), info.URL))
	Expect(t, Equals(repo.Path(), info.Path))
	Expect(t, Equals(up.HEAD(), info.SHA))
	Expect(t, Equals("", info.Pin))
	Expect(t, Equals("", info.Tag))
}

func TestDescribePinnedClone(t *testing.T) {
	up := gittest.New(t)
	oldSHA := twoCommits(up)
	home := home(t)
	Expect(t, NoError(newGitT(t, home, fmt.Sprintf("%s pin:%s", up.URL(), oldSHA[:7])).Download()))
	info := describeOne(t, home)
	Expect(t, Equals(oldSHA, info.SHA))
	Expect(t, Equals(oldSHA[:7], info.Pin))

	// Dropping the pin clears it.
	Expect(t, NoError(newGitT(t, home, up.URL()).Download()))
	Expect(t, Equals("", describeOne(t, home).Pin))
}

func TestDescribeTaggedClone(t *testing.T) {
	up, _ := tagged(t)
	for line, want := range map[string][2]string{
		" tag:^1":     {"^1", "v1.1.0"},
		" tag:v1.0.0": {"v1.0.0", "v1.0.0"},
	} {
		home := home(t)
		Expect(t, NoError(newGitT(t, home, up.URL()+line).Download()))
		info := describeOne(t, home)
		Expect(t, Equals(want[0], info.Tag), line)
		Expect(t, Equals(want[1], info.TagRef), line)
	}
}
