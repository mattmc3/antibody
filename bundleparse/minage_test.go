package bundleparse

import (
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
)

func TestParseBundles_MinAge(t *testing.T) {
	for value, want := range map[string]string{"7": "7", "0": "0", "": ""} {
		bundles, err := ParseBundles("foo/bar min-age:" + value)
		Expect(t, NoError(err), value)
		Expect(t, Equals(want, bundles[0].MinAge), value)
		_, extra := bundles[0].ExtraAnnotations[KeyMinAge]
		Expect(t, !extra, value)
	}
}

func TestParseBundles_MinAgeRejectsNonInteger(t *testing.T) {
	for _, value := range []string{"x", "-1", "1.5", "7d"} {
		_, err := ParseBundles("foo/bar min-age:" + value)
		Expect(t, AnError(err), value)
		Expect(t, Contains(err.Error(), "min-age requires a whole number of days, got '"+value+"'"), value)
	}
}

func TestParseBundles_PresetMinAge(t *testing.T) {
	bundles, err := ParseBundles("preset:foo/bar min-age:14\nfoo/bar")
	Expect(t, NoError(err))
	Expect(t, Equals("14", bundles[0].MinAge))

	_, err = ParseBundles("preset:foo/bar min-age:soon")
	Expect(t, AnError(err))
}
