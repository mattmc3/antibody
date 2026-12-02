package project

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/mattmc3/antibody/internal/config"
)

// nolint: gochecknoglobals
var gitCmdEnv = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=0", "SSH_ASKPASS=0")

type gitProject struct {
	URL     string
	Version string
	Pin     string
	Tag     string
	MinAge  string
	folder  string
	inner   string
}

// NewClonedGit is a git project that was already cloned, so, only Update
// will work here.
func NewClonedGit(home, folderName string) Project {
	return gitProject{
		folder: filepath.Join(home, folderName),
		URL:    escapedPathToURL(folderName),
	}
}

func newGit(cwd, repo, version, inner, pin, tag, minAge string) (Project, error) {
	cfg := config.Get()
	var repoURL string
	if cfg.GitProtocol() == "ssh" {
		repoURL = "git@" + cfg.GitDomain() + ":" + repo
	} else {
		repoURL = "https://" + cfg.GitDomain() + "/" + repo
	}
	switch {
	case strings.HasPrefix(repo, "http://"):
		fallthrough
	case strings.HasPrefix(repo, "https://"):
		fallthrough
	case strings.HasPrefix(repo, "git://"):
		fallthrough
	case strings.HasPrefix(repo, "ssh://"):
		fallthrough
	case strings.HasPrefix(repo, "git@"):
		fallthrough
	case strings.HasPrefix(repo, "file://"):
		repoURL = repo
	}

	// Handle git@ style URLs which url.Parse can't handle
	parseable := repoURL
	if strings.HasPrefix(parseable, "git@") {
		// Convert git@host:path to ssh://git@host/path
		parseable = strings.Replace(parseable, ":", "/", 1)
		parseable = "ssh://" + parseable
	}

	u, err := url.Parse(parseable)
	if err != nil {
		return nil, fmt.Errorf("invalid bundle URL %q: %w", repo, err)
	}
	folder := filepath.Join(cwd, escapedPathFromURL(u))
	return gitProject{
		Version: version,
		URL:     repoURL,
		Pin:     pin,
		Tag:     tag,
		MinAge:  minAge,
		folder:  folder,
		inner:   inner,
	}, nil
}

// nolint: gochecknoglobals
var locks sync.Map

func (g gitProject) Download() error {
	l, _ := locks.LoadOrStore(g.folder, &sync.Mutex{})
	lock := l.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()
	created := false
	if _, err := os.Stat(g.folder); os.IsNotExist(err) {
		created = true
		if err := requireGit(); err != nil {
			return err
		}
		// #nosec
		args := []string{
			"clone",
			"--recursive",
			"--depth", "1",
		}
		switch {
		case g.Tag != "":
			name, err := resolveTag(g.URL, g.Tag)
			if err != nil {
				return err
			}
			args = append(args, "-b", name)
		case g.Version != "":
			args = append(args, "-b", g.Version)
		}
		args = append(args, g.URL, g.folder)
		var cmd = exec.Command("git", args...)
		cmd.Env = gitCmdEnv

		if bts, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git clone failed: %w: %s", err, strings.TrimSpace(string(bts)))
		}
	}
	if g.Pin != "" {
		err := g.ensurePinned()
		if err != nil && created {
			_ = os.RemoveAll(g.folder)
		}
		return err
	}
	if g.Tag != "" {
		if created {
			return g.writeTagSpec()
		}
		return g.ensureTag()
	}
	if created {
		if err := g.applyMinAge(); err != nil {
			_ = os.RemoveAll(g.folder)
			return err
		}
	} else if err := g.ensureBranch(); err != nil {
		return err
	}
	return g.recordMinAge()
}

// ensureBranch moves an existing clone to the requested branch, or to the
// default branch when none is requested. Git only runs on a mismatch.
func (g gitProject) ensureBranch() error {
	if onBranch(g.folder, g.Version) {
		// Only a branch: naming a tag matches while detached.
		if g.Version != "" && isDetached(g.folder) {
			g.clearTagSpec()
		}
		return nil
	}
	if err := requireGit(); err != nil {
		return err
	}
	g.clearTagSpec()
	g.clearPin()
	target := g.Version
	if def, ok := strings.CutPrefix(readGitFile(g.folder, "refs/remotes/origin/HEAD"), "ref: refs/remotes/origin/"); target == "" && ok {
		target = def
	}
	if target == "" {
		def, err := remoteDefaultBranch(g.folder)
		if err != nil {
			return err
		}
		target = def
	}
	refspec := "+refs/heads/" + target + ":refs/remotes/origin/" + target
	if err := gitRun(g.folder, "fetch", "--quiet", "--depth", "1", "origin", refspec); err != nil {
		// branch: also accepts a tag name.
		if g.Version == "" || gitRun(g.folder, "fetch", "--quiet", "--depth", "1", "origin", "tag", target) != nil {
			return err
		}
		if err := gitCheckoutDetach(g.folder, "refs/tags/"+target); err != nil {
			return err
		}
		// Packing records the tag's peeled commit, so onBranch can match it.
		return gitRun(g.folder, "pack-refs", "--all")
	}
	// A single-branch clone only tracks the branch it was cloned with.
	if err := gitRun(g.folder, "remote", "set-branches", "--add", "origin", target); err != nil {
		return err
	}
	if err := gitRun(g.folder, "checkout", "--quiet", "-B", target, "--track", "origin/"+target); err != nil {
		return err
	}
	if g.Version == "" {
		return gitRun(g.folder, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+target)
	}
	return nil
}

// onBranch reports, from .git files alone, whether a clone is on branch, or
// on the default branch when branch is empty. A -b clone records no
// origin/HEAD, so it never matches the default until ensureBranch sets one.
func onBranch(folder, branch string) bool {
	head := headSHA(folder)
	current, onRef := strings.CutPrefix(head, "ref: refs/heads/")
	if branch == "" {
		def, ok := strings.CutPrefix(readGitFile(folder, "refs/remotes/origin/HEAD"), "ref: refs/remotes/origin/")
		return onRef && ok && current == def
	}
	if onRef {
		return current == branch
	}
	return head != "" && tagCommit(folder, branch) == head
}

// tagCommit returns the commit a tag points at, read from a loose ref or
// packed-refs. A loose annotated tag yields its tag object, which never
// matches a commit and so falls through to ensureBranch.
func tagCommit(folder, tag string) string {
	if sha := readGitFile(folder, "refs/tags/"+tag); sha != "" {
		return sha
	}
	ref := "refs/tags/" + tag
	sha := ""
	for line := range strings.Lines(readGitFile(folder, "packed-refs")) {
		line = strings.TrimSpace(line)
		if peeled, ok := strings.CutPrefix(line, "^"); ok && sha != "" {
			return peeled
		}
		if sha != "" {
			return sha
		}
		if fields := strings.Fields(line); len(fields) == 2 && fields[1] == ref {
			sha = fields[0]
		}
	}
	return sha
}

func remoteDefaultBranch(folder string) (string, error) {
	cmd := exec.Command("git", "ls-remote", "--symref", "origin", "HEAD")
	cmd.Dir = folder
	cmd.Env = gitCmdEnv
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git ls-remote failed: %w", err)
	}
	for line := range strings.Lines(string(out)) {
		if ref, ok := strings.CutPrefix(line, "ref: refs/heads/"); ok {
			return strings.Fields(ref)[0], nil
		}
	}
	return "", fmt.Errorf("no default branch found for %s", folder)
}

func gitRun(folder string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = folder
	cmd.Env = gitCmdEnv
	if bts, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s failed: %w: %s", args[0], err, strings.TrimSpace(string(bts)))
	}
	return nil
}

func (g gitProject) Update() error {
	if err := requireGit(); err != nil {
		return err
	}
	log.Println("updating:", g.URL)
	oldRev, err := commit(g.folder)
	if err != nil {
		return err
	}
	if days := minAgeDays(gitConfigValue(g.folder, "antibody", "min-age")); days > 0 {
		err = g.updateMinAge(days)
	} else {
		err = g.pull()
	}
	if err != nil {
		return err
	}
	rev, err := commit(g.folder)
	if err != nil {
		return err
	}
	if rev != oldRev {
		log.Println("updated:", g.URL, oldRev, "->", rev)
	}
	return nil
}

// pull fetches and rebases onto the upstream branch with autostash, so a
// plugin clone with local edits still updates.
func (g gitProject) pull() error {
	if err := gitRun(g.folder, "fetch", "--quiet"); err != nil {
		return err
	}
	upstream, err := gitOutput(g.folder, "rev-parse", "--abbrev-ref", "@{upstream}")
	if err != nil {
		// No upstream branch means nothing to update to.
		return nil
	}
	// A shallow graft can hide the shared history, and a rebase would then
	// replay commits that are already upstream and conflict.
	if isShallow(g.folder) && gitRun(g.folder, "merge-base", "--is-ancestor", "HEAD", upstream) != nil {
		err = g.resetTo(upstream)
	} else {
		err = g.rebase(upstream)
	}
	if err != nil {
		return err
	}
	return updateSubmodules(g.folder)
}

// rebase keeps local edits that no longer apply in the stash; git would
// otherwise leave conflict markers in a file the shell sources.
func (g gitProject) rebase(upstream string) error {
	if err := gitRun(g.folder, "rebase", "--quiet", "--autostash", upstream); err != nil {
		return err
	}
	if conflicted, _ := gitOutput(g.folder, "diff", "--name-only", "--diff-filter=U"); conflicted != "" {
		if err := gitRun(g.folder, "reset", "--quiet", "--hard"); err != nil {
			return err
		}
		g.warnStashed()
	}
	return nil
}

// resetTo takes upstream as-is, carrying local edits across in the stash.
func (g gitProject) resetTo(upstream string) error {
	stashed := gitRun(g.folder, "diff", "--quiet", "HEAD") != nil &&
		gitRun(g.folder, "stash", "push", "--quiet") == nil
	if err := gitRun(g.folder, "reset", "--quiet", "--hard", upstream); err != nil {
		return err
	}
	if stashed && gitRun(g.folder, "stash", "pop", "--quiet") != nil {
		if err := gitRun(g.folder, "reset", "--quiet", "--hard", upstream); err != nil {
			return err
		}
		g.warnStashed()
	}
	return nil
}

func (g gitProject) warnStashed() {
	log.Printf("%s: local changes conflicted, kept in the stash (git -C %s stash pop)", g.URL, g.folder)
}

func updateSubmodules(folder string) error {
	if _, err := os.Stat(filepath.Join(folder, ".gitmodules")); err != nil {
		return nil
	}
	if err := gitRun(folder, "submodule", "--quiet", "sync", "--recursive"); err != nil {
		return err
	}
	return gitRun(folder, "submodule", "--quiet", "update", "--init", "--recursive")
}

func commit(folder string) (string, error) {
	// #nosec
	cmd := exec.Command("git", "rev-parse", "--short", "HEAD")
	cmd.Dir = folder
	rev, err := cmd.Output()
	return strings.ReplaceAll(string(rev), "\n", ""), err
}

func gitCheckoutDetach(folder, sha string) error {
	cmd := exec.Command("git", "checkout", "--quiet", "--detach", sha)
	cmd.Dir = folder
	cmd.Env = gitCmdEnv
	if bts, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git checkout failed: %w: %s", err, strings.TrimSpace(string(bts)))
	}
	return nil
}

func (g gitProject) ensurePinned() error {
	g.clearTagSpec()
	// A pin may be abbreviated, so it matches as a prefix of the full SHA.
	// Pins are hex, so a "ref: ..." HEAD never matches.
	if strings.HasPrefix(headSHA(g.folder), g.Pin) {
		return nil
	}
	if err := requireGit(); err != nil {
		return err
	}
	if gitCheckoutDetach(g.folder, g.Pin) == nil {
		return g.recordPin()
	}
	args := []string{"fetch", "--quiet", "--depth", "1", "origin", g.Pin}
	if len(g.Pin) != 40 && len(g.Pin) != 64 {
		// A remote only answers full IDs, so an abbreviation resolves
		// against fetched history: commits only, no file contents.
		args = []string{"fetch", "--quiet", "--filter=tree:0"}
		if isShallow(g.folder) {
			args = append(args, "--unshallow")
		}
		args = append(args, "origin")
	}
	err := gitRun(g.folder, args...)
	if err == nil {
		err = gitCheckoutDetach(g.folder, g.Pin)
	}
	if err != nil {
		return fmt.Errorf("pin commit '%s' not found for %s: %w", g.Pin, g.URL, err)
	}
	return g.recordPin()
}

// recordPin notes the pin in the clone's git config for list --long. It
// only runs after a checkout, so a matching clone still reads nothing.
func (g gitProject) recordPin() error {
	return gitRun(g.folder, "config", "antibody.pin", g.Pin)
}

func (g gitProject) clearPin() {
	if gitConfigValue(g.folder, "antibody", "pin") != "" {
		_ = gitRun(g.folder, "config", "--unset-all", "antibody.pin")
	}
}

// headSHA reads .git/HEAD directly so a correctly pinned clone can be
// verified without spawning git. A detached HEAD holds the bare SHA;
// anything else ("ref: ..." or a read error) fails the match and takes
// the checkout path.
func headSHA(folder string) string {
	return readGitFile(folder, "HEAD")
}

func readGitFile(folder, name string) string {
	data, err := os.ReadFile(filepath.Join(folder, ".git", name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func escapedPathFromURL(u *url.URL) string {
	result := u.String()
	result = strings.ReplaceAll(result, ":", "-COLON-")
	result = strings.ReplaceAll(result, "/", "-SLASH-")
	result = strings.ReplaceAll(result, "@", "-AT-")
	return result
}

// isDetached reports whether a clone's HEAD is a bare commit, as for a pin
// or a branch: naming a tag. Read from .git/HEAD, so no git is spawned.
func isDetached(folder string) bool {
	head := headSHA(folder)
	return head != "" && !strings.HasPrefix(head, "ref: ")
}

func escapedPathToURL(path string) string {
	result := path
	result = strings.ReplaceAll(result, "-AT-", "@")
	result = strings.ReplaceAll(result, "-SLASH-", "/")
	result = strings.ReplaceAll(result, "-COLON-", ":")
	return result
}

func EscapedPathToURL(path string) string {
	return escapedPathToURL(path)
}

func (g gitProject) Path() string {
	return filepath.Join(g.folder, g.inner)
}
