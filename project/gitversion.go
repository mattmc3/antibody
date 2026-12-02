package project

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

// nolint: gochecknoglobals
var gitChecks sync.Map

type gitCheck struct{ err error }

// requireGit checks, once per git binary, that git is 2.29 or newer: the
// first with SHA-256 repos, and past the tree:0 filter short pins fetch
// with. Only paths about to clone or fetch call it, so loading a matching
// clone never does.
func requireGit() error {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return fmt.Errorf("git not found: %w", err)
	}
	if cached, ok := gitChecks.Load(gitPath); ok {
		return cached.(gitCheck).err
	}
	out, _ := exec.Command(gitPath, "--version").Output()
	var check gitCheck
	if version, ok := parseGitVersion(string(out)); !ok {
		if version == "" {
			version = "an unknown version"
		}
		check.err = fmt.Errorf("antibody needs git 2.29 or newer, found %s; upgrade git, or stay on antibody 7.1", version)
	}
	gitChecks.Store(gitPath, check)
	return check.err
}

// parseGitVersion reads `git --version` output, returning the version and
// whether it is at least 2.29.
func parseGitVersion(out string) (string, bool) {
	fields := strings.Fields(out)
	if len(fields) < 3 || fields[0] != "git" || fields[1] != "version" {
		return "", false
	}
	version := fields[2]
	if end := strings.IndexFunc(version, func(r rune) bool { return (r < '0' || r > '9') && r != '.' }); end >= 0 {
		version = version[:end]
	}
	version = strings.TrimRight(version, ".")
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		return version, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return version, false
	}
	return version, major > 2 || (major == 2 && minor >= 29)
}
