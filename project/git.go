package project

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	folder  string
	inner   string
}

// NewClonedGit is a git project that was already cloned, so, only Update
// will work here.
func NewClonedGit(home, folderName string) Project {
	folderPath := filepath.Join(home, folderName)
	version, err := branch(folderPath)
	if err != nil {
		version = ""
	}
	url := escapedPathToURL(folderName)
	return gitProject{
		folder:  folderPath,
		Version: version,
		URL:     url,
	}
}

func newGit(cwd, repo, version, inner, pin string) (Project, error) {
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
	if pin != "" {
		folder = folder + "-SLASH-tree-SLASH-" + shortSHA(pin)
	}
	return gitProject{
		Version: version,
		URL:     repoURL,
		Pin:     pin,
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
		// #nosec
		args := []string{
			"clone",
			"--recursive",
			"--depth", "1",
		}
		if g.Version != "" {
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
	if !created {
		return g.ensureBranch()
	}
	return nil
}

// ensureBranch moves an existing clone to the requested branch, or to the
// default branch when none is requested. Git only runs on a mismatch.
func (g gitProject) ensureBranch() error {
	if onBranch(g.folder, g.Version) {
		return nil
	}
	target := g.Version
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
	log.Println("updating:", g.URL)
	oldRev, err := commit(g.folder)
	if err != nil {
		return err
	}
	// #nosec
	args := []string{
		"pull",
		"--recurse-submodules",
		"origin",
	}
	if g.Version != "" {
		args = append(args, g.Version)
	}
	cmd := exec.Command("git", args...)
	cmd.Env = gitCmdEnv

	cmd.Dir = g.folder
	if bts, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git update failed: %w: %s", err, strings.TrimSpace(string(bts)))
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
	if headSHA(g.folder) == g.Pin {
		return nil
	}
	if err := gitCheckoutDetach(g.folder, g.Pin); err != nil {
		// Try fetching the commit if it's not present locally.
		cmd := exec.Command("git", "fetch", "--depth", "1", "origin", g.Pin)
		cmd.Dir = g.folder
		cmd.Env = gitCmdEnv
		if bts, ferr := cmd.CombinedOutput(); ferr != nil {
			return fmt.Errorf("git fetch failed: %w: %s", ferr, strings.TrimSpace(string(bts)))
		}
		return gitCheckoutDetach(g.folder, g.Pin)
	}
	return nil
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

func branch(folder string) (string, error) {
	// #nosec
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = folder
	branch, err := cmd.Output()
	return strings.ReplaceAll(string(branch), "\n", ""), err
}

func escapedPathFromURL(u *url.URL) string {
	result := u.String()
	result = strings.ReplaceAll(result, ":", "-COLON-")
	result = strings.ReplaceAll(result, "/", "-SLASH-")
	result = strings.ReplaceAll(result, "@", "-AT-")
	return result
}

// shortSHA returns the folder-name form of a pin. Only the clone folder
// uses it; validation and HEAD comparison always use the full SHA.
func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// nolint: gochecknoglobals
var pinnedFolderPattern = regexp.MustCompile(`-SLASH-tree-SLASH-[0-9a-f]{7,40}$`)

// isPinnedFolder reports whether a clone folder name is a pinned clone.
// The pin SHA is part of the folder name, so no git state is consulted.
func isPinnedFolder(folder string) bool {
	return pinnedFolderPattern.MatchString(folder)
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

// nolint: gochecknoglobals
var pinnedURLSuffix = regexp.MustCompile(`/tree/[0-9a-f]{7,40}$`)

// TrimPinSuffix removes the /tree/<sha> suffix a pinned clone's
// unescaped folder name carries, leaving the plain repo URL.
func TrimPinSuffix(url string) string {
	return pinnedURLSuffix.ReplaceAllString(url, "")
}

func (g gitProject) Path() string {
	return filepath.Join(g.folder, g.inner)
}
