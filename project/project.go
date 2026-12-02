package project

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/mattmc3/antibody/bundleparse"
	"golang.org/x/sync/errgroup"
)

// Project is basically any kind of project (git, local, svn, bzr, nfs...)
type Project interface {
	Download() error
	Update() error
	Path() string
}

// New parses a bundle line and returns the project it refers to.
func New(home, line string) (Project, error) {
	parsed, err := bundleparse.ParseBundleLine(line)
	if err != nil {
		return nil, err
	}
	if parsed.Name == "" {
		return nil, fmt.Errorf("not a bundle line: %q", line)
	}
	return NewFromParsed(home, parsed)
}

// NewFromParsed returns the project an already-parsed bundle refers to.
func NewFromParsed(home string, parsed bundleparse.Bundle) (Project, error) {
	if IsLocal(parsed.Name) {
		return NewLocal(parsed.Name)
	}
	return newGit(home, parsed.Name, parsed.Branch, parsed.Path, parsed.Pin, parsed.Tag, parsed.MinAge)
}

// CloneRoot returns the top-level clone directory for the given bundle line.
func CloneRoot(home, line string) (string, error) {
	proj, err := New(home, line)
	if err != nil {
		return "", err
	}
	if git, ok := proj.(gitProject); ok {
		return git.folder, nil
	}
	return proj.Path(), nil
}

// List all projects in the given folder
func List(home string) (result []string, err error) {
	entries, err := os.ReadDir(home)
	if err != nil {
		return result, err
	}
	for _, entry := range entries {
		if entry.IsDir() && entry.Name()[0] != '.' {
			result = append(result, entry.Name())
		}
	}
	return result, nil
}

// Update all projects in the given folder
func Update(home string, parallelism int) error {
	return update(home, parallelism, false)
}

// UpdateDryRun reports what Update would change without changing anything.
// It fetches, but never merges, checks out, or deepens a clone.
func UpdateDryRun(home string, parallelism int) error {
	return update(home, parallelism, true)
}

func update(home string, parallelism int, dryRun bool) error {
	folders, err := List(home)
	if err != nil {
		return err
	}
	var (
		g      errgroup.Group
		mu     sync.Mutex
		failed []error
	)
	// Workers never return an error to the group, so one failure does not
	// hide the rest; each is kept with its repo URL.
	run := func(url string, update func() error) {
		g.Go(func() error {
			if err := update(); err != nil {
				mu.Lock()
				failed = append(failed, fmt.Errorf("%s: %w", url, err))
				mu.Unlock()
			}
			return nil
		})
	}
	g.SetLimit(parallelism)
	for _, folder := range folders {
		folderPath := filepath.Join(home, folder)
		url := escapedPathToURL(folder)
		if isDetached(folderPath) {
			spec := tagSpec(folderPath)
			if !bundleparse.IsTagRange(spec) {
				log.Println("skipping detached repo:", url)
				continue
			}
			tagged := gitProject{folder: folderPath, URL: url, Tag: spec}
			if dryRun {
				run(url, tagged.checkTag)
			} else {
				run(url, tagged.updateTag)
			}
			continue
		}
		cloned := NewClonedGit(home, folder).(gitProject)
		if dryRun {
			run(url, cloned.checkUpdate)
		} else {
			run(url, cloned.Update)
		}
	}
	_ = g.Wait()
	slices.SortFunc(failed, func(a, b error) int { return strings.Compare(a.Error(), b.Error()) })
	return errors.Join(failed...)
}
