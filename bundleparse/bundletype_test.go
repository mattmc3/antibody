package bundleparse

import (
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
)

// Cases from antidote's parser.bats "__type__ classification".
func TestClassifyBundle(t *testing.T) {
	for name, want := range map[string]bundleType{
		"foo/bar":                                typeRepo,
		"foo/bar.git":                            typeRepo,
		"https://github.com/foo/bar":             typeURL,
		"https://gitlab.com/group/subgroup/repo": typeURL,
		"https://gist.github.com/abc123def456":   typeURL,
		"file:///tmp/repo":                       typeURL,
		"git@bitbucket.org:foo/bar":              typeSSH,
		"$foo/bar":                               typeLocal,
		"$foo/bar/baz.zsh":                       typeLocal,
		"~foo/bar":                               typeLocal,
		"~/foo":                                  typeLocal,
		"./foo.zsh":                              typeLocal,
		"../foo.zsh":                             typeLocal,
		"/abs/path":                              typeLocal,
		"foobar":                                 typeWord,
		"foo/bar/":                               typeInvalid,
		"foo/bar/baz":                            typeInvalid,
		"foo:bar":                                typeInvalid,
		"a:b/c":                                  typeInvalid,
		"foo@bar":                                typeInvalid,
		"bad@gitsite.com/foo/bar":                typeInvalid,
		"http:/badsite.com/foo/bar":              typeInvalid,
		"foo/b ar":                               typeInvalid,
	} {
		Expect(t, Equals(want, classifyBundle(name)), name)
	}
}

func TestParseBundles_InvalidBundle(t *testing.T) {
	for _, name := range []string{"foo/bar/baz", "foo/bar/", "foo:bar", "foo@bar", "http:/badsite.com/foo/bar"} {
		_, err := ParseBundles("ok/repo\n" + name)
		Expect(t, AnError(err), name)
		Expect(t, Contains(err.Error(), "line 2: invalid bundle '"+name+"'"), name)
	}
}

func TestParseBundles_BareWordNeedsUsing(t *testing.T) {
	_, err := ParseBundles("foobar")
	Expect(t, AnError(err))
	Expect(t, Contains(err.Error(), "invalid bundle 'foobar'. Are you missing a 'using:' directive?"))
}

func TestParseBundleLine_BareWordNeedsUsing(t *testing.T) {
	_, err := ParseBundleLine("foobar")
	Expect(t, AnError(err))
	Expect(t, Contains(err.Error(), "Are you missing a 'using:' directive?"))
}

func TestParseBundles_InvalidUsingTarget(t *testing.T) {
	for _, target := range []string{"a:b", "foo@bar", "foobar", "foo/bar/baz"} {
		_, err := ParseBundles("using:" + target + "\ngit")
		Expect(t, AnError(err), target)
		Expect(t, Contains(err.Error(), "line 1: invalid using: target '"+target+"'"), target)
	}
}

func TestParseBundles_InvalidPresetTarget(t *testing.T) {
	for _, target := range []string{"a:b", "foo@bar", "foobar"} {
		_, err := ParseBundles("preset:" + target + " branch:main")
		Expect(t, AnError(err), target)
		Expect(t, Contains(err.Error(), "line 1: invalid preset: target '"+target+"'"), target)
	}
}

func TestParseBundles_ValidFormsStillParse(t *testing.T) {
	input := "foo/bar\nhttps://gitlab.com/group/subgroup/repo\ngit@github.com:foo/baz\n~/local\n$ZDOTDIR/plugins\nusing:ohmyzsh/ohmyzsh\ngit"
	bundles, err := ParseBundles(input)
	Expect(t, NoError(err))
	Expect(t, Equals(7, len(bundles)))
}
