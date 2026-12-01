package bundleparse

import (
	"strings"
	"testing"

	. "github.com/mattmc3/antibody/internal/expect"
)

func TestValidatePinAccepts(t *testing.T) {
	for _, pin := range []string{"abc1234", sha, strings.Repeat("b", 64)} {
		Expect(t, NoError(ValidatePin("foo/bar", pin)), pin)
	}
}

func TestValidatePinRejectsLength(t *testing.T) {
	for _, pin := range []string{"abc123", strings.Repeat("b", 65)} {
		err := ValidatePin("foo/bar", pin)
		Expect(t, AnError(err), pin)
		Expect(t, Contains(err.Error(), "7 to 64 hex characters"), pin)
	}
}

// A tag name in pin: is a common mistake; point at tag: instead.
func TestValidatePinRejectsTagName(t *testing.T) {
	for _, pin := range []string{"v1.2.3", "ABC1234", "main"} {
		err := ValidatePin("foo/bar", pin)
		Expect(t, AnError(err), pin)
		Expect(t, Contains(err.Error(), "is not a commit SHA; for a tag, use 'tag:"+pin+"'"), pin)
	}
}

func TestValidatePinIgnoresLocalBundles(t *testing.T) {
	Expect(t, NoError(ValidatePin("~/foo", "v1")))
}
