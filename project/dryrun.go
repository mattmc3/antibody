package project

import (
	"errors"
	"fmt"
	"log"
	"os/exec"
	"strings"
)

// checkUpdate reports where Update would move a branch clone. It fetches,
// so the comparison is against the remote, but changes no checkout.
func (g gitProject) checkUpdate() error {
	if err := requireGit(); err != nil {
		return err
	}
	if err := gitRun(g.folder, "fetch", "--quiet"); err != nil {
		return err
	}
	target := "@{upstream}"
	if days := minAgeDays(gitConfigValue(g.folder, "antibody", "min-age")); days > 0 {
		sha, err := g.minAgeSHA(days, target)
		if err != nil {
			return err
		}
		if sha == "" {
			log.Printf("%s: no commits older than %d days, would skip", g.URL, days)
			return nil
		}
		target = sha
	}
	// Already at or past the target, eg: a min-age commit behind HEAD.
	if gitRun(g.folder, "merge-base", "--is-ancestor", target, "HEAD") == nil {
		return nil
	}
	oldRev, err := gitOutput(g.folder, "rev-parse", "--short", "HEAD")
	if err != nil {
		return err
	}
	newRev, err := gitOutput(g.folder, "rev-parse", "--short", target)
	if err != nil {
		return err
	}
	log.Println("would update:", g.URL, oldRev, "->", newRev)
	return nil
}

// checkTag reports which tag a tag: range clone would move to.
func (g gitProject) checkTag() error {
	if err := requireGit(); err != nil {
		return err
	}
	name, err := resolveTag(g.URL, g.Tag)
	if errors.Is(err, errNoTag) {
		log.Println(err, "- would leave it where it is")
		return nil
	}
	if err != nil {
		return err
	}
	head := headSHA(g.folder)
	if current, err := gitOutput(g.folder, "rev-parse", "--verify", "--quiet", "refs/tags/"+name+"^{commit}"); err == nil && current == head {
		return nil
	}
	log.Println("would update:", g.URL, shortRev(head), "->", name)
	return nil
}

func gitOutput(folder string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = folder
	cmd.Env = gitCmdEnv
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s failed: %w", args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}
