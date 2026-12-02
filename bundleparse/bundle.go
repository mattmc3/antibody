package bundleparse

import (
	"fmt"
	"maps"
	"regexp"
	"strings"
)

type Bundle struct {
	Name             string
	Kind             string
	Branch           string
	Path             string
	Pin              string
	Tag              string
	MinAge           string
	DeferOptions     string
	Conditional      string
	Autoload         string
	Pre              string
	Post             string
	FpathRule        string
	Line             int
	ExtraAnnotations map[string]string
}

const (
	KeyKind         = "kind"
	KeyBranch       = "branch"
	KeyPath         = "path"
	KeyPin          = "pin"
	KeyTag          = "tag"
	KeyMinAge       = "min-age"
	KeyDeferOptions = "defer-options"
	KeyConditional  = "conditional"
	KeyAutoload     = "autoload"
	KeyPre          = "pre"
	KeyPost         = "post"
	KeyFpathRule    = "fpath-rule"

	KindZsh      = "zsh"
	KindPath     = "path"
	KindFpath    = "fpath"
	KindDefer    = "defer"
	KindClone    = "clone"
	KindAutoload = "autoload"

	FpathRuleAppend  = "append"
	FpathRulePrepend = "prepend"
)

var validKindValues = map[string]struct{}{
	KindZsh:      {},
	KindPath:     {},
	KindFpath:    {},
	KindDefer:    {},
	KindClone:    {},
	KindAutoload: {},
}

var validFpathRules = map[string]struct{}{
	FpathRuleAppend:  {},
	FpathRulePrepend: {},
}

type ParseError struct {
	Line int
	Err  error
}

func (e ParseError) Error() string {
	return fmt.Sprintf("line %d: %v", e.Line, e.Err)
}

func (e ParseError) Unwrap() error {
	return e.Err
}

// ParseBundles parses a multi-line bundle specification.
// Each non-empty line is passed through ParseLine, then validated and
// converted into a Bundle struct.
func ParseBundles(input string) ([]Bundle, error) {
	bundles, _, err := ParseBundlesWith(input, Context{})
	return bundles, err
}

// Context is parser state that outlives a single line: the presets in
// effect and the active using: line.
type Context struct {
	Presets Presets
	Using   *ParsedLine
}

// ParseBundlesWith parses input starting from the given context and returns
// the context in effect afterwards, so a caller bundling a plugins file one
// call at a time can carry it across calls.
func ParseBundlesWith(input string, ctx Context) ([]Bundle, Context, error) {
	input = strings.ReplaceAll(input, "\r\n", "\n")
	input = strings.ReplaceAll(input, "\r", "\n")
	lines := strings.Split(input, "\n")
	bundles := make([]Bundle, 0, len(lines))
	usingDirective := ctx.Using

	carried := Presets{}
	maps.Copy(carried, ctx.Presets)
	cloned := clones{}

	for idx, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}

		parsed, err := ParseLine(line)
		if err != nil {
			return nil, Context{}, ParseError{Line: idx + 1, Err: err}
		}

		switch parsed.Directive {
		case UsingDirective:
			if err := validateTarget("using", parsed.Name); err != nil {
				return nil, Context{}, ParseError{Line: idx + 1, Err: err}
			}
			using := parsed
			usingDirective = &using
			if isLocalName(parsed.Name) {
				continue
			}
			// A repo using: also clones its repo, whether or not words follow.
			entry := ParsedLine{Directive: BundleDirective, Name: parsed.Name, Annotations: maps.Clone(parsed.Annotations)}
			delete(entry.Annotations, KeyPath)
			entry.Annotations[KeyKind] = KindClone
			parsed = entry
		case PresetDirective:
			if err := validateTarget("preset", parsed.Name); err != nil {
				return nil, Context{}, ParseError{Line: idx + 1, Err: err}
			}
			if err := validateAnnotations(parsed.Name, parsed.Annotations); err != nil {
				return nil, Context{}, ParseError{Line: idx + 1, Err: err}
			}
			carried.set(parsed.Name, parsed.Annotations)
			continue
		}

		if parsed.Directive != BundleDirective || parsed.Name == "" {
			continue
		}

		// a bare word under a path-style using: resolves to its own
		// subdirectory, so the target's preset is not its preset
		presetable := true
		if usingDirective != nil && classifyBundle(parsed.Name) == typeWord {
			presetable = !isLocalName(usingDirective.Name)
			parsed = applyUsingDirective(parsed, *usingDirective)
		}
		if presetable {
			carried.apply(parsed)
		}

		bundle, err := bundleFromParsed(parsed)
		if err != nil {
			return nil, Context{}, ParseError{Line: idx + 1, Err: err}
		}
		if err := cloned.check(bundle); err != nil {
			return nil, Context{}, ParseError{Line: idx + 1, Err: err}
		}
		bundle.Line = idx + 1
		bundles = append(bundles, bundle)
	}

	return bundles, Context{Presets: carried, Using: usingDirective}, nil
}

// ParseBundleLine parses a single bundle definition line.
func ParseBundleLine(line string) (Bundle, error) {
	parsed, err := ParseLine(line)
	if err != nil {
		return Bundle{}, err
	}
	if parsed.Directive != BundleDirective {
		return Bundle{}, nil
	}
	if parsed.Name == "" {
		return Bundle{}, nil
	}

	bundle, err := bundleFromParsed(parsed)
	if err != nil {
		return Bundle{}, err
	}
	return bundle, nil
}

// applyUsingDirective expands a bare word under a using: line. Under a repo,
// the word becomes a path inside it; under a local dir, the word names its
// own subdirectory. Either way the word inherits the using: annotations.
func applyUsingDirective(parsed ParsedLine, using ParsedLine) ParsedLine {
	word := parsed.Name
	if prefix := strings.TrimSuffix(using.Annotations[KeyPath], "/"); prefix != "" {
		word = prefix + "/" + word
	}
	if isLocalName(using.Name) {
		parsed.Name = strings.TrimSuffix(using.Name, "/") + "/" + word
	} else {
		parsed.Name = using.Name
		if _, ok := parsed.Annotations[KeyPath]; !ok {
			parsed.Annotations[KeyPath] = word
		}
	}

	for key, value := range using.Annotations {
		if key == KeyPath {
			continue
		}
		if _, ok := parsed.Annotations[key]; ok {
			continue
		}
		parsed.Annotations[key] = value
	}

	return parsed
}

func bundleFromParsed(parsed ParsedLine) (Bundle, error) {
	if parsed.Directive != BundleDirective {
		return Bundle{}, fmt.Errorf("parsed line is not a bundle")
	}
	if strings.TrimSpace(parsed.Name) == "" {
		return Bundle{}, fmt.Errorf("missing bundle name")
	}
	if err := validateBundleName(parsed.Name); err != nil {
		return Bundle{}, err
	}

	bundle := Bundle{Name: parsed.Name}
	var extras map[string]string

	if value, ok := parsed.Annotations[KeyKind]; ok {
		if err := validateKind(value); err != nil {
			return Bundle{}, err
		}
		bundle.Kind = value
	}
	if value, ok := parsed.Annotations[KeyBranch]; ok {
		bundle.Branch = value
	}
	if value, ok := parsed.Annotations[KeyPath]; ok {
		bundle.Path = value
	}
	if value, ok := parsed.Annotations[KeyPin]; ok {
		bundle.Pin = value
	}
	if value, ok := parsed.Annotations[KeyTag]; ok {
		if err := ValidateTag(parsed.Name, value); err != nil {
			return Bundle{}, err
		}
		bundle.Tag = value
	}
	if value, ok := parsed.Annotations[KeyDeferOptions]; ok {
		bundle.DeferOptions = value
	}
	if value, ok := parsed.Annotations[KeyMinAge]; ok {
		if err := validateMinAge(value); err != nil {
			return Bundle{}, err
		}
		bundle.MinAge = value
	}
	// tag: picks the commit itself, so pin: or branch: alongside it conflicts.
	if bundle.Tag != "" {
		for _, other := range [][2]string{{KeyPin, bundle.Pin}, {KeyBranch, bundle.Branch}} {
			if other[1] != "" {
				return Bundle{}, fmt.Errorf("tag: cannot be combined with %s: for %q", other[0], parsed.Name)
			}
		}
	}
	if value, ok := parsed.Annotations[KeyConditional]; ok {
		bundle.Conditional = value
	}
	if value, ok := parsed.Annotations[KeyAutoload]; ok {
		bundle.Autoload = value
	}
	if value, ok := parsed.Annotations[KeyPre]; ok {
		bundle.Pre = value
	}
	if value, ok := parsed.Annotations[KeyPost]; ok {
		bundle.Post = value
	}
	if value, ok := parsed.Annotations[KeyFpathRule]; ok {
		if err := validateFpathRule(value); err != nil {
			return Bundle{}, err
		}
		bundle.FpathRule = value
	}

	for key, value := range parsed.Annotations {
		switch key {
		case KeyKind, KeyBranch, KeyPath, KeyPin, KeyTag, KeyMinAge, KeyDeferOptions, KeyConditional, KeyAutoload, KeyPre, KeyPost, KeyFpathRule:
			continue
		default:
			if extras == nil {
				extras = make(map[string]string, len(parsed.Annotations))
			}
			extras[key] = value
		}
	}

	if extras == nil {
		extras = map[string]string{}
	}
	bundle.ExtraAnnotations = extras

	if bundle.Kind == "" {
		bundle.Kind = KindZsh
	}

	return bundle, nil
}

// validateAnnotations checks the values a directive line carries, which is
// otherwise only done when a bundle line is turned into a Bundle.
func validateAnnotations(name string, annotations map[string]string) error {
	if value, ok := annotations[KeyKind]; ok {
		if err := validateKind(value); err != nil {
			return err
		}
	}
	if value, ok := annotations[KeyPin]; ok {
		if err := ValidatePin(name, value); err != nil {
			return err
		}
	}
	if value, ok := annotations[KeyTag]; ok {
		if err := ValidateTag(name, value); err != nil {
			return err
		}
	}
	if value, ok := annotations[KeyMinAge]; ok {
		if err := validateMinAge(value); err != nil {
			return err
		}
	}
	if value, ok := annotations[KeyFpathRule]; ok {
		return validateFpathRule(value)
	}
	return nil
}

// nolint: gochecknoglobals
var (
	pinHexPattern = regexp.MustCompile(`^[0-9a-f]+$`)
	pinSHAPattern = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
)

// ValidatePin accepts lowercase hex commit SHAs from 7 characters up to a
// full SHA-256 ID. Local bundles ignore pins.
func ValidatePin(name, pin string) error {
	if pin == "" || isLocalName(name) {
		return nil
	}
	if !pinHexPattern.MatchString(pin) {
		return fmt.Errorf("'pin:%s' is not a commit SHA; for a tag, use 'tag:%s'", pin, pin)
	}
	if !pinSHAPattern.MatchString(pin) {
		return fmt.Errorf("pin requires a commit SHA of 7 to 64 hex characters, got %q", pin)
	}
	return nil
}

// validateMinAge takes a whole number of days; empty means the default.
func validateMinAge(value string) error {
	for _, c := range value {
		if c < '0' || c > '9' {
			return fmt.Errorf("min-age requires a whole number of days, got '%s'", value)
		}
	}
	return nil
}

// An empty kind: or fpath-rule: means the default, as in antidote.
func validateKind(value string) error {
	if _, ok := validKindValues[value]; !ok && value != "" {
		return fmt.Errorf("unexpected kind value: '%s'", value)
	}
	return nil
}

func validateFpathRule(value string) error {
	if _, ok := validFpathRules[value]; !ok && value != "" {
		return fmt.Errorf("unexpected fpath rule: '%s'", value)
	}
	return nil
}
