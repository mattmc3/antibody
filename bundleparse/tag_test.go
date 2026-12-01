package bundleparse

import (
	"strings"
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
)

func TestParseBundles_Tag(t *testing.T) {
	bundles, err := ParseBundles("foo/bar tag:v1.2.3")
	Expect(t, NoError(err))
	Expect(t, Equals("v1.2.3", bundles[0].Tag))
	_, extra := bundles[0].ExtraAnnotations[KeyTag]
	Expect(t, !extra)
}

func TestValidateTagAccepts(t *testing.T) {
	for _, tag := range []string{"v1.2.3", "1.0", "release/1.0", "*", "^1", "^1.2", "^1.2.3", "^0.2"} {
		Expect(t, NoError(ValidateTag("foo/bar", tag)), tag)
	}
}

func TestValidateTagRejectsRange(t *testing.T) {
	for _, tag := range []string{"^", "^1.2.3.4", "^v1", "^1.x", "**"} {
		err := ValidateTag("foo/bar", tag)
		Expect(t, AnError(err), tag)
		Expect(t, Contains(err.Error(), "unsupported tag range"), tag)
	}
}

func TestValidateTagRejectsName(t *testing.T) {
	for _, tag := range []string{"a:b", "a?b", "a[b", `a\b`, "a~b", "a b"} {
		err := ValidateTag("foo/bar", tag)
		Expect(t, AnError(err), tag)
		Expect(t, Contains(err.Error(), "is not a tag name or range"), tag)
	}
}

func TestValidateTagIgnoresLocalBundles(t *testing.T) {
	Expect(t, NoError(ValidateTag("~/foo", "a:b")))
}

func TestParseBundles_TagCannotCombine(t *testing.T) {
	for key, line := range map[string]string{
		"pin":    "foo/bar tag:v1 pin:" + sha,
		"branch": "foo/bar tag:v1 branch:main",
	} {
		_, err := ParseBundles(line)
		Expect(t, AnError(err), line)
		Expect(t, Contains(err.Error(), "tag: cannot be combined with "+key+":"), line)
	}
}

func TestParseBundles_ConflictingTag(t *testing.T) {
	_, err := ParseBundles("foo/bar tag:v1\nfoo/bar tag:v2")
	Expect(t, AnError(err))
	Expect(t, Contains(err.Error(), "line 2"))
	Expect(t, Contains(err.Error(), "conflicting tag"))
}

func TestParseBundles_InconsistentTag(t *testing.T) {
	_, err := ParseBundles("foo/bar tag:v1\nfoo/bar path:lib")
	Expect(t, AnError(err))
	Expect(t, Contains(err.Error(), "inconsistent tag"))
}

func TestParseBundles_PresetCarriesTag(t *testing.T) {
	input := strings.Join([]string{
		"preset:foo/bar tag:^1",
		"foo/bar path:lib",
		"foo/bar path:plugins/git",
	}, "\n")
	bundles, err := ParseBundles(input)
	Expect(t, NoError(err))
	for _, b := range bundles {
		Expect(t, Equals("^1", b.Tag))
	}
}

func TestParseBundles_PresetRejectsBadTag(t *testing.T) {
	_, err := ParseBundles("preset:foo/bar tag:^x")
	Expect(t, AnError(err))
	Expect(t, Contains(err.Error(), "unsupported tag range"))
}
