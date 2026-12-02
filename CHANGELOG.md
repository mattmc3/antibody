# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [7.2.0] - 2026-12-01

### Added
- `tag:` annotation to hold or follow tags. `tag:v1.2.3` stays on that
  tag and `update` skips it; `tag:*`, `tag:^1`, `tag:^1.2`, and
  `tag:^1.2.3` follow the highest stable version tag in that range,
  and `update` moves them forward. Versions compare numerically and
  pre-releases are skipped
- `min-age` keeps bundles a number of days behind upstream, so a bad
  push has time to be noticed. `[bundle] min-age` in the config sets a
  default and a `min-age:<days>` annotation overrides it per bundle.
  Pinned and `tag:` bundles ignore it
- `defer-options` for `zsh-defer` flags (eg: `-t 1`): `[defer] options`
  in the config, or a `defer-options:"<flags>"` annotation per bundle
- `antibody update -n/--dry-run` prints what `update` would move
  without changing any clone
- `antibody list -l/--long` prints each clone's repo, path, URL, SHA,
  and any pin or tag
- `$ANTIBODY_CONFIG` names the config file, ahead of the XDG one

### Changed
- Requires git 2.29 or newer, checked once before cloning or fetching
- `pin:` accepts abbreviated SHAs down to 7 characters, and
  64-character SHA-256 IDs. A full SHA is still the stronger lock. A
  tag name in `pin:` is an error that points to `tag:`
- Pinned bundles check out in the repo's normal clone folder instead
  of a separate `-SLASH-tree-SLASH-<sha>` folder. Old pinned folders
  are left on disk; remove them by hand
- Invalid bundle names fail when the plugins file is parsed, with
  antidote's messages: a bare word with no `using:`, `owner/repo/more`,
  a trailing `/`, and `:` or `@` outside a URL. These used to fail only
  when the clone reached the network. `using:` and `preset:` targets
  get the same check
- `update` rebases onto the upstream branch with autostash instead of
  running `git pull`, so a clone with local edits still updates. Edits
  that conflict stay in the stash, out of the plugin files
- A repo `using:` line clones its repo even with no words after it
- `#` starts a comment only at the start of a word, so values like
  `branch:fix#12` stay whole
- An empty annotation value (eg: `branch:`) means the default, and
  still overrides a preset
- Error messages for annotations, `kind:`, and `fpath-rule:` match
  antidote's wording

### Fixed
- Editing or dropping `branch:` on an existing clone had no effect
- Under `using:<repo>` with no `path:`, a bare word resolved to
  `<repo>/<word>` instead of `<word>`, and under a local
  `using:<dir>`, bare words did not resolve to `<dir>/<word>`
- `using:` did not carry across the one-call-per-line `antibody bundle`
  that `antibody init` generates; it now carries through
  `$ANTIBODY_USING`
- `update` reported only the first failure; it now reports each one,
  with its repo URL
- `update` failed on a shallow clone after an upstream force push; it
  now takes upstream as-is
- The release workflow ran changelog text as shell commands, which
  left the v7.1.0 release without binaries

## [7.1.0] - 2026-08-15

### Added
- `preset:<bundle>` directive, setting fallback annotations for every
  later entry of that bundle so `pin:` and friends need not repeat on
  each line. Keyed by the repo, so the short, https, and ssh spellings
  share one set; local bundles key on their resolved path, so `~/foo`,
  `$HOME/foo`, and the absolute path share one set. Line-level and
  `using:` values win
- Presets carry across the one-call-per-line `antibody bundle` that
  `antibody init` generates, through an exported `$ANTIBODY_PRESETS`

### Changed
- Entries of one repo that disagree on `pin:` or `branch:`, including one
  entry carrying it and another not, now fail before anything is cloned,
  naming the line. Such a file loaded the same plugin twice at different
  revisions, or silently served the second entry the first entry's clone

### Fixed
- `kind:autoload` bundles and the `autoload:` annotation name their
  functions directory instead of indexing `$fpath`, so the functions load
  under `setopt ksh_arrays`
- A theme repo shipping several `.zsh-theme` files sources only the one
  named for the repo, so `romkatv/powerlevel10k` no longer also sources
  the powerlevel9k compatibility shim
- A `kind:clone` bundle emits no load script again when it carries an
  `autoload:` or `conditional:` annotation. `pre:` and `post:` hooks
  still run

## [7.0.1] - 2026-07-10

### Changed
- Replaced the kingpin CLI library with Go standard library flag parsing;
  help output is reformatted slightly and stacked short flags (eg: `-du`)
  are no longer accepted
- Replaced testify with an internal assertion package; antibody now has
  no test-only dependencies
- Absorbed the bundleparse library into this repo as an importable
  package; go.mod is down to x/sync and BurntSushi/toml

### Fixed
- `antibody help <command>` and `-h` after a subcommand show that
  command's usage

## [7.0.0] - 2026-07-05

### Added
- Config file support via `~/.config/antibody/antibody.toml` (git domain
  and protocol, fpath rule, defer bundle, home dir, completions dir)
- `kind:defer` bundles, deferred with romkatv/zsh-defer
- `kind:autoload` bundles and the `autoload:` annotation
- `pre:` and `post:` hook annotations
- `if:` conditional annotation
- `fpath-rule:` annotation with append/prepend rules
- `pin:` annotation to pin a bundle to a specific commit (full 40-char SHA)
- Quoted values in bundle annotations
- `antibody completions zsh` subcommand; `--fpath` writes the `_antibody`
  file to the completions dir and prints its path
- `antibody list --dirs` and `--url` flags

### Changed
- Moved project to mattmc3/antibody; this fork is actively maintained and
  targets feature parity with antidote
- Tab completion for `antibody` now uses zsh's completion system, with
  subcommand descriptions and bundle name completion
- Bundle lines are parsed with the same parser as antidote, so
  `.zsh_plugins.txt` files work in both
- Updated to Go 1.26 and refreshed all dependencies

### Fixed
- Bundle outputs `$HOME` instead of absolute paths, so generated files are
  portable across machines
- Plugins with multiple .zsh files source only their main init file, the
  same one antidote picks
- fpath lines are emitted before source lines so completions load reliably
- Plugins files with Windows or bare carriage-return line endings parse
  correctly

[Unreleased]: https://github.com/mattmc3/antibody/compare/v7.1.0...HEAD
[7.1.0]: https://github.com/mattmc3/antibody/compare/v7.0.1...v7.1.0
[7.0.1]: https://github.com/mattmc3/antibody/compare/v7.0.0...v7.0.1
[7.0.0]: https://github.com/mattmc3/antibody/compare/v6.1.1...v7.0.0
