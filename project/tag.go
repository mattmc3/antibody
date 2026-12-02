package project

import (
	"errors"
	"fmt"
	"log"
	"os/exec"
	"strings"

	"github.com/mattmc3/antibody/bundleparse"
)

// errNoTag marks a tag: range the remote's tags cannot satisfy.
var errNoTag = errors.New("no matching tag")

// resolveTag turns a tag: value into a tag name, listing the remote's tags
// only for a range.
func resolveTag(url, spec string) (string, error) {
	if !bundleparse.IsTagRange(spec) {
		return spec, nil
	}
	cmd := exec.Command("git", "ls-remote", "--tags", "--refs", url)
	cmd.Env = gitCmdEnv
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("could not list tags for %s: %w", url, err)
	}
	return pickTag(string(out), spec, url)
}

// pickTag returns the highest stable version tag in ls-remote output that
// satisfies the range. Versions compare numerically; on a tie the
// v-prefixed spelling wins, so the pick is stable.
func pickTag(refs, spec, name string) (string, error) {
	r, err := bundleparse.ParseTagRange(spec)
	if err != nil {
		return "", err
	}
	found := false
	best, bestTag := [3]uint64{}, ""
	for line := range strings.Lines(refs) {
		_, ref, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok {
			continue
		}
		tag := strings.TrimPrefix(ref, "refs/tags/")
		v, ok := bundleparse.TagVersion(tag)
		if !ok {
			continue
		}
		found = true
		if !r.Matches(v) {
			continue
		}
		cmp := bundleparse.CompareVersions(v, best)
		if bestTag == "" || cmp > 0 || (cmp == 0 && strings.HasPrefix(tag, "v")) {
			best, bestTag = v, tag
		}
	}
	switch {
	case !found:
		return "", fmt.Errorf("%s has no version tags; use pin:<sha> instead: %w", name, errNoTag)
	case bestTag == "":
		return "", fmt.Errorf("no version tag matching %q for %s: %w", spec, name, errNoTag)
	}
	return bestTag, nil
}

// ensureTag moves an existing clone to its tag. A detached clone already
// recorded with this spec is a match, read from files alone.
func (g gitProject) ensureTag() error {
	if isDetached(g.folder) && tagSpec(g.folder) == g.Tag {
		return nil
	}
	if err := requireGit(); err != nil {
		return err
	}
	name, err := resolveTag(g.URL, g.Tag)
	if err != nil {
		return err
	}
	return g.checkoutTag(name)
}

func (g gitProject) checkoutTag(name string) error {
	if err := gitRun(g.folder, "fetch", "--quiet", "--depth", "1", "origin", "tag", name); err != nil {
		return err
	}
	if err := gitCheckoutDetach(g.folder, "refs/tags/"+name); err != nil {
		return err
	}
	g.clearPin()
	return g.writeTagSpec()
}

// updateTag moves a tag: range clone to the highest tag its range allows.
// A range nothing matches any more leaves the clone where it is.
func (g gitProject) updateTag() error {
	if err := requireGit(); err != nil {
		return err
	}
	log.Println("updating:", g.URL)
	name, err := resolveTag(g.URL, g.Tag)
	if errors.Is(err, errNoTag) {
		log.Println(err, "- leaving it where it is")
		return nil
	}
	if err != nil {
		return err
	}
	oldRev := headSHA(g.folder)
	if err := g.checkoutTag(name); err != nil {
		return err
	}
	if rev := headSHA(g.folder); rev != oldRev {
		log.Println("updated:", g.URL, shortRev(oldRev), "->", name)
	}
	return nil
}

func shortRev(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// tagSpec returns the tag: spec recorded in a clone's git config as
// antibody.tag, read without spawning git.
func tagSpec(folder string) string {
	return gitConfigValue(folder, "antibody", "tag")
}

func (g gitProject) writeTagSpec() error {
	return gitRun(g.folder, "config", "antibody.tag", g.Tag)
}

// clearTagSpec only spawns git when there is a spec to remove.
func (g gitProject) clearTagSpec() {
	if tagSpec(g.folder) != "" {
		_ = gitRun(g.folder, "config", "--unset-all", "antibody.tag")
	}
}
