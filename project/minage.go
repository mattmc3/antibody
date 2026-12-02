package project

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mattmc3/antibody/internal/config"
)

// minAgeDays resolves a min-age value from a line or a clone; empty falls
// back to the config default. Values are validated at parse time.
func minAgeDays(value string) int {
	if value == "" {
		return config.Get().BundleMinAge()
	}
	n, _ := strconv.Atoi(value)
	return n
}

// applyMinAge moves a fresh clone back to the newest commit at least
// min-age days old. A depth-1 clone has no history to search, so it is
// deepened first. With nothing that old, the latest commit stays.
func (g gitProject) applyMinAge() error {
	days := minAgeDays(g.MinAge)
	if days == 0 {
		return nil
	}
	if err := g.unshallow(); err != nil {
		return err
	}
	sha, err := g.minAgeSHA(days, "HEAD")
	if err != nil {
		return err
	}
	if sha == "" {
		log.Printf("%s: no commits older than %d days, using latest", g.URL, days)
		return nil
	}
	return gitRun(g.folder, "reset", "--quiet", "--hard", sha)
}

// updateMinAge advances no further than the newest upstream commit at least
// min-age days old. Nothing that old yet is a skip, not a failure.
func (g gitProject) updateMinAge(days int) error {
	args := []string{"fetch", "--quiet"}
	if isShallow(g.folder) {
		args = append(args, "--unshallow")
	}
	if err := gitRun(g.folder, args...); err != nil {
		return err
	}
	sha, err := g.minAgeSHA(days, "@{upstream}")
	if err != nil {
		return err
	}
	if sha == "" {
		log.Printf("%s: no commits older than %d days, skipping update", g.URL, days)
		return nil
	}
	if err := gitRun(g.folder, "merge", "--quiet", "--ff-only", sha); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(g.folder, ".gitmodules")); err == nil {
		return gitRun(g.folder, "submodule", "--quiet", "update", "--init", "--recursive")
	}
	return nil
}

func (g gitProject) minAgeSHA(days int, ref string) (string, error) {
	cmd := exec.Command("git", "rev-list", "-1", fmt.Sprintf("--before=%d days ago", days), ref)
	cmd.Dir = g.folder
	cmd.Env = gitCmdEnv
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git rev-list failed: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// recordMinAge stores the line's min-age in the clone's git config, since
// update never reads the plugins file. Git only runs when it changes.
func (g gitProject) recordMinAge() error {
	if gitConfigValue(g.folder, "antibody", "min-age") == g.MinAge {
		return nil
	}
	if g.MinAge == "" {
		return gitRun(g.folder, "config", "--unset-all", "antibody.min-age")
	}
	return gitRun(g.folder, "config", "antibody.min-age", g.MinAge)
}

func (g gitProject) unshallow() error {
	if !isShallow(g.folder) {
		return nil
	}
	return gitRun(g.folder, "fetch", "--quiet", "--unshallow")
}

func isShallow(folder string) bool {
	_, err := os.Stat(filepath.Join(folder, ".git", "shallow"))
	return err == nil
}
