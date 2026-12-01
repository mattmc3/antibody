package bundleparse

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// TagRange is a parsed tag: range. Locked counts the leading version parts
// a match must share with Floor; Floor is also the lowest version allowed.
type TagRange struct {
	Locked int
	Floor  [3]uint64
}

// nolint: gochecknoglobals
var (
	tagRangePattern = regexp.MustCompile(`^\^\d+(\.\d+(\.\d+)?)?$`)
	tagVersion      = regexp.MustCompile(`^v?(\d+)(?:\.(\d+)(?:\.(\d+))?)?$`)
)

// IsTagRange reports whether a tag: value is a range rather than a tag
// name. Git bans * and ^ in ref names, so the two never clash.
func IsTagRange(spec string) bool {
	return strings.HasPrefix(spec, "*") || strings.HasPrefix(spec, "^")
}

// ParseTagRange parses `*`, `^N`, `^N.M`, or `^N.M.P`. A caret locks up to
// and including its first non-zero part, or every given part when all are
// zero, so ^1.2 is 1.x and ^0.2 is 0.2.x.
func ParseTagRange(spec string) (TagRange, error) {
	if spec == "*" {
		return TagRange{}, nil
	}
	if !tagRangePattern.MatchString(spec) {
		return TagRange{}, fmt.Errorf("unsupported tag range %q", spec)
	}
	parts := strings.Split(spec[1:], ".")
	var r TagRange
	r.Locked = len(parts)
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return TagRange{}, fmt.Errorf("unsupported tag range %q", spec)
		}
		r.Floor[i] = n
		if n != 0 && r.Locked == len(parts) {
			r.Locked = i + 1
		}
	}
	return r, nil
}

// TagVersion parses a version-number tag (v1.2.3, 1.2). Pre-releases and
// other tags report false.
func TagVersion(tag string) ([3]uint64, bool) {
	var v [3]uint64
	m := tagVersion.FindStringSubmatch(tag)
	if m == nil {
		return v, false
	}
	for i, part := range m[1:] {
		if part == "" {
			continue
		}
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// Matches reports whether a version satisfies the range.
func (r TagRange) Matches(v [3]uint64) bool {
	for i := range r.Locked {
		if v[i] != r.Floor[i] {
			return false
		}
	}
	return CompareVersions(v, r.Floor) >= 0
}

// CompareVersions orders two parsed tag versions.
func CompareVersions(a, b [3]uint64) int {
	for i := range a {
		switch {
		case a[i] < b[i]:
			return -1
		case a[i] > b[i]:
			return 1
		}
	}
	return 0
}

// ValidateTag checks a tag: value for repo bundles. Local bundles ignore it.
func ValidateTag(name, tag string) error {
	if tag == "" || isLocalName(name) {
		return nil
	}
	if IsTagRange(tag) {
		if _, err := ParseTagRange(tag); err != nil {
			return fmt.Errorf("unsupported tag range %q for %q; use *, ^N, ^N.M, or ^N.M.P", tag, name)
		}
		return nil
	}
	if strings.ContainsAny(tag, " \t~:?[\\") {
		return fmt.Errorf("%q is not a tag name or range for %q; use a tag name, *, ^N, ^N.M, or ^N.M.P", tag, name)
	}
	return nil
}
