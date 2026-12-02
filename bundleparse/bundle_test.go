package bundleparse

import (
	"strings"
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
)

func TestParseBundleLine(t *testing.T) {
	bundle, err := ParseBundleLine(`foo/bar kind:zsh branch:main path:plugins/git`)
	Expect(t, NoError(err))

	want := Bundle{
		Name:             "foo/bar",
		Kind:             "zsh",
		Branch:           "main",
		Path:             "plugins/git",
		ExtraAnnotations: map[string]string{},
	}

	Expect(t, DeepEquals(want, bundle))
}

func TestParseBundleLine_AdditionalAnnotations(t *testing.T) {
	bundle, err := ParseBundleLine(`foo/bar kind:zsh pin:v1 branch:main conditional:if-true autoload:yes pre:"echo hi" post:'echo bye' fpath-rule:prepend unknown:yes`)
	Expect(t, NoError(err))

	want := Bundle{
		Name:        "foo/bar",
		Kind:        "zsh",
		Branch:      "main",
		Pin:         "v1",
		Conditional: "if-true",
		Autoload:    "yes",
		Pre:         "echo hi",
		Post:        "echo bye",
		FpathRule:   "prepend",
		ExtraAnnotations: map[string]string{
			"unknown": "yes",
		},
	}

	Expect(t, DeepEquals(want, bundle))
}

func TestParseBundles(t *testing.T) {
	input := strings.Join([]string{
		`# comment line`,
		`foo/bar kind:zsh branch:main path:plugins/git`,
		``,
		`ohmyzsh/ohmyzsh kind:zsh path:plugins/git`,
	}, "\n")

	bundles, err := ParseBundles(input)
	Expect(t, NoError(err))

	want := []Bundle{
		{
			Name:             "foo/bar",
			Kind:             "zsh",
			Branch:           "main",
			Path:             "plugins/git",
			Line:             2,
			ExtraAnnotations: map[string]string{},
		},
		{
			Name:             "ohmyzsh/ohmyzsh",
			Kind:             "zsh",
			Path:             "plugins/git",
			Line:             4,
			ExtraAnnotations: map[string]string{},
		},
	}

	Expect(t, DeepEquals(want, bundles))
}

func TestParseBundles_UsingDirectiveAppliesToBareBundle(t *testing.T) {
	input := strings.Join([]string{
		`using:ohmyzsh/ohmyzsh kind:zsh`,
		`foo`,
	}, "\n")

	bundles, err := ParseBundles(input)
	Expect(t, NoError(err))

	want := []Bundle{
		{
			Name:             "ohmyzsh/ohmyzsh",
			Kind:             "clone",
			Line:             1,
			ExtraAnnotations: map[string]string{},
		},
		{
			Name:             "ohmyzsh/ohmyzsh",
			Kind:             "zsh",
			Path:             "foo",
			Line:             2,
			ExtraAnnotations: map[string]string{},
		},
	}

	Expect(t, DeepEquals(want, bundles))
}

func TestParseBundles_UsingDirectivePreservesExplicitPath(t *testing.T) {
	input := strings.Join([]string{
		`using:ohmyzsh/ohmyzsh kind:zsh`,
		`foo path:plugins/foo`,
	}, "\n")

	bundles, err := ParseBundles(input)
	Expect(t, NoError(err))

	want := []Bundle{
		{
			Name:             "ohmyzsh/ohmyzsh",
			Kind:             "clone",
			Line:             1,
			ExtraAnnotations: map[string]string{},
		},
		{
			Name:             "ohmyzsh/ohmyzsh",
			Kind:             "zsh",
			Path:             "plugins/foo",
			Line:             2,
			ExtraAnnotations: map[string]string{},
		},
	}

	Expect(t, DeepEquals(want, bundles))
}

func TestParseBundles_UsingDirectiveAppliesToMultipleBareBundles(t *testing.T) {
	input := strings.Join([]string{
		`using:ohmyzsh/ohmyzsh path:plugins pin:abcdef`,
		`git`,
		`extract`,
	}, "\n")

	bundles, err := ParseBundles(input)
	Expect(t, NoError(err))

	want := []Bundle{
		{
			Name:             "ohmyzsh/ohmyzsh",
			Kind:             "clone",
			Pin:              "abcdef",
			Line:             1,
			ExtraAnnotations: map[string]string{},
		},
		{
			Name:             "ohmyzsh/ohmyzsh",
			Kind:             "zsh",
			Path:             "plugins/git",
			Pin:              "abcdef",
			Line:             2,
			ExtraAnnotations: map[string]string{},
		},
		{
			Name:             "ohmyzsh/ohmyzsh",
			Kind:             "zsh",
			Path:             "plugins/extract",
			Pin:              "abcdef",
			Line:             3,
			ExtraAnnotations: map[string]string{},
		},
	}

	Expect(t, DeepEquals(want, bundles))
}

func TestParseBundleLine_DefaultsKindToZsh(t *testing.T) {
	bundle, err := ParseBundleLine(`foo/bar`)
	Expect(t, NoError(err))
	Expect(t, Equals(KindZsh, bundle.Kind))
}

func TestParseBundleLine_InvalidAnnotation(t *testing.T) {
	bundle, err := ParseBundleLine(`foo/bar kind:zsh unknown:yes`)
	Expect(t, NoError(err))
	Expect(t, Equals("yes", bundle.ExtraAnnotations["unknown"]))
}

func TestParseBundleLine_InvalidKind(t *testing.T) {
	_, err := ParseBundleLine(`foo/bar kind:invalid`)
	Expect(t, AnError(err), "invalid kind should error")
}

func TestParseBundleLine_AllowedKindValues(t *testing.T) {
	kinds := []string{KindZsh, KindPath, KindFpath, KindDefer, KindClone, KindAutoload}
	for _, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			bundle, err := ParseBundleLine(`foo/bar kind:` + kind)
			Expect(t, NoError(err), "kind %q", kind)
			Expect(t, Equals(kind, bundle.Kind))
		})
	}
}

func TestParseBundleLine_InvalidFpathRule(t *testing.T) {
	_, err := ParseBundleLine(`foo/bar fpath-rule:invalid`)
	Expect(t, AnError(err), "invalid fpath-rule should error")
}

func TestParseBundleLine_AllowedFpathRules(t *testing.T) {
	rules := []string{FpathRuleAppend, FpathRulePrepend}
	for _, rule := range rules {
		t.Run(rule, func(t *testing.T) {
			bundle, err := ParseBundleLine(`foo/bar fpath-rule:` + rule)
			Expect(t, NoError(err), "fpath-rule %q", rule)
			Expect(t, Equals(rule, bundle.FpathRule))
		})
	}
}

func TestParseBundles_InvalidLine(t *testing.T) {
	_, err := ParseBundles("foo kind\nfoo kind:zsh")
	Expect(t, AnError(err), "malformed line should error")
	Expect(t, Contains(err.Error(), "line 1"))
}

func TestParseBundles_LaterLineError(t *testing.T) {
	_, err := ParseBundles("foo/bar kind:zsh\n# comment\nfoo kind:invalid")
	Expect(t, AnError(err), "invalid kind on later line should error")
	Expect(t, Contains(err.Error(), "line 3"))
}

func TestParseBundles_EmptyAndCommentOnly(t *testing.T) {
	bundles, err := ParseBundles("# only comment\n   \n")
	Expect(t, NoError(err))
	Expect(t, Equals(0, len(bundles)))
}

// A path-style using: resolves each bare word to its own subdirectory.
func TestParseBundles_PathUsingResolvesWordsToSubdirs(t *testing.T) {
	for _, tc := range []struct{ input, name, path, kind string }{
		{"using:~/myplugins\ngit", "~/myplugins/git", "", KindZsh},
		{"using:~/myplugins/\ngit", "~/myplugins/git", "", KindZsh},
		{"using:~/myplugins path:zsh\ngit", "~/myplugins/zsh/git", "", KindZsh},
		{"using:~/myplugins\ngit path:sub", "~/myplugins/git", "sub", KindZsh},
		{"using:~/myplugins kind:fpath\ngit", "~/myplugins/git", "", KindFpath},
	} {
		bundles, err := ParseBundles(tc.input)
		Expect(t, NoError(err), tc.input)
		Expect(t, Equals(1, len(bundles)), tc.input)
		Expect(t, Equals(tc.name, bundles[0].Name), tc.input)
		Expect(t, Equals(tc.path, bundles[0].Path), tc.input)
		Expect(t, Equals(tc.kind, bundles[0].Kind), tc.input)
	}
}

// A repo using: clones its repo even with no words after it, keeping its
// annotations but not path:; kind: there is only the default for words.
func TestParseBundles_UsingRepoEmitsCloneEntry(t *testing.T) {
	bundles, err := ParseBundles("using:foo/bar path:plugins kind:fpath branch:main\ngit")
	Expect(t, NoError(err))
	Expect(t, Equals(2, len(bundles)))
	Expect(t, Equals("foo/bar", bundles[0].Name))
	Expect(t, Equals(KindClone, bundles[0].Kind))
	Expect(t, Equals("", bundles[0].Path))
	Expect(t, Equals("main", bundles[0].Branch))
	Expect(t, Equals(1, bundles[0].Line))
	Expect(t, Equals(KindFpath, bundles[1].Kind))
	Expect(t, Equals("plugins/git", bundles[1].Path))

	bundles, err = ParseBundles("using:foo/bar")
	Expect(t, NoError(err))
	Expect(t, Equals(1, len(bundles)))
	Expect(t, Equals(KindClone, bundles[0].Kind))
}

func TestParseBundles_LocalUsingEmitsNoEntry(t *testing.T) {
	bundles, err := ParseBundles("using:~/local\ngit")
	Expect(t, NoError(err))
	Expect(t, Equals(1, len(bundles)))
	Expect(t, Equals("~/local/git", bundles[0].Name))
}

func TestParseBundles_BareCarriageReturns(t *testing.T) {
	bundles, err := ParseBundles("a/b\rc/d\r")
	Expect(t, NoError(err))
	Expect(t, Equals(2, len(bundles)))
}

// An empty value means "use the default", and still beats a preset.
func TestParseBundles_EmptyAnnotationValue(t *testing.T) {
	bundles, err := ParseBundles("preset:foo/bar branch:dev\nfoo/bar branch: kind: fpath-rule:")
	Expect(t, NoError(err))
	Expect(t, Equals("", bundles[0].Branch))
	Expect(t, Equals(KindZsh, bundles[0].Kind))
	Expect(t, Equals("", bundles[0].FpathRule))
}

func TestParseBundles_AntidoteErrorWording(t *testing.T) {
	for line, want := range map[string]string{
		"foo/bar kind":           "Expecting 'key:value' form for annotation 'kind'",
		"foo/bar kind:nope":      "unexpected kind value: 'nope'",
		"foo/bar fpath-rule:nah": "unexpected fpath rule: 'nah'",
	} {
		_, err := ParseBundles(line)
		Expect(t, AnError(err), line)
		Expect(t, Contains(err.Error(), want), line)
	}
}

func TestParseBundles_DeferOptions(t *testing.T) {
	bundles, err := ParseBundles(`foo/bar kind:defer defer-options:"-t 1"`)
	Expect(t, NoError(err))
	Expect(t, Equals("-t 1", bundles[0].DeferOptions))
	_, extra := bundles[0].ExtraAnnotations[KeyDeferOptions]
	Expect(t, !extra)
}
