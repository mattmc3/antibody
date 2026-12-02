package project

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mattmc3/antibody/bundleparse"
)

// Info describes one clone, as list --long shows it.
type Info struct {
	Repo   string
	Path   string
	URL    string
	SHA    string
	Pin    string
	Tag    string
	TagRef string
}

// Describe reports every clone under home with its checked-out commit and
// any pin or tag it was cloned for.
func Describe(home string) ([]Info, error) {
	folders, err := List(home)
	if err != nil {
		return nil, err
	}
	infos := make([]Info, 0, len(folders))
	for _, folder := range folders {
		path := filepath.Join(home, folder)
		url := escapedPathToURL(folder)
		sha, err := gitOutput(path, "rev-parse", "HEAD")
		if err != nil {
			return nil, fmt.Errorf("%s: %w", url, err)
		}
		info := Info{Repo: shortRepoName(url), Path: path, URL: url, SHA: sha, Tag: tagSpec(path)}
		// A leftover pin record on a clone back on a branch is not a pin.
		if isDetached(path) {
			info.Pin = gitConfigValue(path, "antibody", "pin")
		}
		if info.Tag != "" {
			info.TagRef, _ = gitOutput(path, "describe", "--tags", "--exact-match", "HEAD")
		}
		infos = append(infos, info)
	}
	return infos, nil
}

// shortRepoName is the owner/repo form of a URL, as antidote prints it. An
// SSH URL is kept whole.
func shortRepoName(url string) string {
	name := strings.TrimSuffix(url, ".git")
	if bundleparse.IsSSHURL(name) {
		return name
	}
	parts := strings.FieldsFunc(name, func(r rune) bool { return r == '/' || r == ':' })
	if len(parts) < 2 {
		return name
	}
	return parts[len(parts)-2] + "/" + parts[len(parts)-1]
}
