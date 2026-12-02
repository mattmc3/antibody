package bundleparse

import (
	"fmt"
	"strings"
)

type bundleType int

const (
	typeInvalid bundleType = iota
	typeLocal
	typeURL
	typeSSH
	typeRepo
	typeWord
)

// classifyBundle sorts a bundle name the way antidote's bundle_type does,
// in the same order: a:b/c is invalid, not a repo, because the : test
// comes before the / test.
func classifyBundle(name string) bundleType {
	switch {
	case strings.TrimSpace(name) == "":
		return typeInvalid
	case isLocalName(name):
		return typeLocal
	case strings.Contains(name, "://"):
		return typeURL
	case IsSSHURL(name):
		return typeSSH
	case strings.ContainsAny(name, ":@ \t"):
		return typeInvalid
	case strings.Count(name, "/") >= 2, strings.HasSuffix(name, "/"):
		return typeInvalid
	case strings.Contains(name, "/"):
		return typeRepo
	}
	return typeWord
}

// IsSSHURL matches user@host:path/more.
func IsSSHURL(name string) bool {
	at := strings.Index(name, "@")
	if at < 0 {
		return false
	}
	colon := strings.Index(name[at:], ":")
	return colon >= 0 && strings.Contains(name[at+colon:], "/")
}

func validateBundleName(name string) error {
	switch classifyBundle(name) {
	case typeInvalid:
		return fmt.Errorf("invalid bundle '%s'", name)
	case typeWord:
		return fmt.Errorf("invalid bundle '%s'. Are you missing a 'using:' directive?", name)
	}
	return nil
}

// validateTarget checks a using: or preset: target, which must name a repo
// or a local path.
func validateTarget(directive, target string) error {
	switch classifyBundle(target) {
	case typeInvalid, typeWord:
		return fmt.Errorf("invalid %s: target '%s'", directive, target)
	}
	return nil
}
