package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"

	"github.com/mattmc3/antibody/antibodylib"
	"github.com/mattmc3/antibody/bundleparse"
	"github.com/mattmc3/antibody/internal/config"
	"github.com/mattmc3/antibody/project"
	"github.com/mattmc3/antibody/shell"
)

// nolint: gochecknoglobals
var version = "7.2.0-dev"

// cliOptions holds the values of all command line flags.
type cliOptions struct {
	parallelism int
	showVersion bool
	dirs        bool
	urls        bool
	fpath       bool
	dryRun      bool
	long        bool
}

// nolint: gochecknoglobals
var opts = cliOptions{parallelism: runtime.NumCPU()}

// nolint: gochecknoinits
func init() {
	log.SetOutput(os.Stderr)
	log.SetPrefix("antibody: ")
	log.SetFlags(0)
}

func main() {
	_, err := config.Load()
	fatalIfError(err, "failed to parse config")

	rootFlags := newFlagSet("antibody")
	rootFlags.BoolVar(&opts.showVersion, "version", false, versionUsage)
	rootFlags.Alias("v", "version")
	rest := rootFlags.parse(os.Args[1:])

	if opts.showVersion {
		fmt.Println("antibody version " + version)
		return
	}
	if len(rest) == 0 {
		help(nil)
		return
	}

	cmd, args := rest[0], rest[1:]
	switch cmd {
	case "help":
		help(args)
	case "bundle":
		bundle(newFlagSet("bundle").parse(args))
	case "update":
		fs := newFlagSet("update")
		fs.BoolVar(&opts.dryRun, "dry-run", false, dryRunUsage)
		fs.Alias("n", "dry-run")
		fs.parse(args)
		update(opts.dryRun)
	case "home":
		newFlagSet("home").parse(args)
		fmt.Println(findHome())
	case "purge":
		purge(requiredArg(newFlagSet("purge").parse(args), "bundle"))
	case "list", "ls":
		fs := newFlagSet("list")
		fs.BoolVar(&opts.dirs, "dirs", false, dirsUsage)
		fs.Alias("d", "dirs")
		fs.BoolVar(&opts.urls, "url", false, urlUsage)
		fs.Alias("u", "url")
		fs.BoolVar(&opts.long, "long", false, longUsage)
		fs.Alias("l", "long")
		fs.parse(args)
		if opts.long {
			listLong()
			return
		}
		list(opts.dirs, opts.urls)
	case "path":
		path(requiredArg(newFlagSet("path").parse(args), "bundle"))
	case "init":
		newFlagSet("init").parse(args)
		sh, err := shell.Init()
		fatalIfError(err, "failed to init")
		fmt.Println(sh)
	case "completions":
		fs := newFlagSet("completions")
		fs.BoolVar(&opts.fpath, "fpath", false, fpathUsage)
		completions(requiredArg(fs.parse(args), "shell"), opts.fpath)
	default:
		fatalf("expected command but got %q, try --help", cmd)
	}
}

func requiredArg(rest []string, name string) string {
	if len(rest) == 0 {
		fatalf("required argument '%s' not provided, try --help", name)
	}
	return rest[0]
}

func bundle(bundles []string) {
	var input io.Reader
	if stdinPiped() && len(bundles) == 0 {
		input = os.Stdin
	} else {
		input = bytes.NewBufferString(strings.Join(bundles, " "))
	}
	ab := antibodylib.New(findHome(), input, opts.parallelism)
	ab.Context = contextFromEnv()
	sh, err := ab.Bundle()
	fatalIfError(err, "failed to bundle")
	fmt.Println(sh)
	for _, export := range contextExports(ab.Context) {
		fmt.Println(export)
	}
}

// contextFromEnv reads the presets and using: line an earlier dynamic-mode
// call exported. The exports outlive that call, so a static bundling must
// not pick them up.
func contextFromEnv() bundleparse.Context {
	var ctx bundleparse.Context
	if !dynamicMode() {
		return ctx
	}
	readEnvJSON("ANTIBODY_PRESETS", &ctx.Presets)
	readEnvJSON("ANTIBODY_USING", &ctx.Using)
	return ctx
}

func readEnvJSON(name string, v any) {
	raw := os.Getenv(name)
	if raw == "" {
		return
	}
	if err := json.Unmarshal([]byte(raw), v); err != nil {
		log.Printf("ignoring unreadable $%s: %v", name, err)
	}
}

// contextExports returns the lines that hand the context to the next
// dynamic-mode call, which the shell picks up by sourcing this output.
func contextExports(ctx bundleparse.Context) []string {
	if !dynamicMode() {
		return nil
	}
	var exports []string
	if len(ctx.Presets) > 0 {
		exports = append(exports, envExport("ANTIBODY_PRESETS", ctx.Presets))
	}
	if ctx.Using != nil {
		exports = append(exports, envExport("ANTIBODY_USING", ctx.Using))
	}
	return exports
}

func envExport(name string, v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		log.Printf("could not export %s: %v", name, err)
		return ""
	}
	return "export " + name + "=" + singleQuote(string(data))
}

// dynamicMode reports whether antibody init's shell function is sourcing this
// output, which is the only case where parser context carries between calls.
func dynamicMode() bool {
	return os.Getenv("ANTIBODY_DYNAMIC") == "true"
}

func singleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func update(dryRun bool) {
	home := findHome()
	if dryRun {
		fmt.Printf("Checking all bundles in %v...\n", home)
		fatalIfError(project.UpdateDryRun(home, opts.parallelism), "failed to check for updates")
		return
	}
	fmt.Printf("Updating all bundles in %v...\n", home)
	fatalIfError(project.Update(home, opts.parallelism), "failed to update")
}

func purge(bundle string) {
	home := findHome()
	fmt.Printf("Removing %s...\n", bundle)
	root, err := project.CloneRoot(home, bundle)
	fatalIfError(err, "failed to purge")
	if _, err := os.Stat(root); err != nil {
		fatalf("%s does not exist on expected location: %s", bundle, root)
	}
	fatalIfError(os.RemoveAll(root), "failed to purge")
	fmt.Println("removed!")
}

func list(dirs, urls bool) {
	var home = findHome()
	projects, err := project.List(home)
	fatalIfError(err, "failed to list bundles")

	switch {
	case dirs:
		for _, b := range projects {
			fmt.Println(filepath.Join(home, b))
		}
	case urls:
		for _, b := range projects {
			fmt.Println(project.EscapedPathToURL(b))
		}
	default:
		w := tabwriter.NewWriter(os.Stdout, 0, 1, 4, ' ', tabwriter.TabIndent)
		for _, b := range projects {
			if _, err := fmt.Fprintf(w, "%s\t%s\n", project.EscapedPathToURL(b), filepath.Join(home, b)); err != nil {
				fatalIfError(err, "failed to write")
			}
		}
		fatalIfError(w.Flush(), "failed to flush")
	}
}

// listLong prints each clone in antidote's list --long layout.
func listLong() {
	infos, err := project.Describe(findHome())
	fatalIfError(err, "failed to list bundles")
	for _, info := range infos {
		fmt.Printf("Repo:   %s\nPath:   %s\nURL:    %s\nSHA:    %s\n", info.Repo, info.Path, info.URL, info.SHA)
		if info.Pin != "" {
			fmt.Printf("Pinned: %s\n", info.Pin)
		}
		switch {
		case bundleparse.IsTagRange(info.Tag):
			ref := info.TagRef
			if ref == "" {
				ref = "untagged"
			}
			fmt.Printf("Tag:    %s (%s)\n", info.Tag, ref)
		case info.Tag != "":
			fmt.Printf("Tag:    %s\n", info.Tag)
		}
		fmt.Println()
	}
}

func path(bundle string) {
	home := findHome()
	root, err := project.CloneRoot(home, bundle)
	fatalIfError(err, "failed to find path")
	if _, err := os.Stat(root); err != nil {
		fatalf("%s does not exist in cloned paths", bundle)
	}
	fmt.Println(root)
}

func completions(forShell string, fpath bool) {
	if fpath {
		file, err := shell.CompletionsFpath(forShell)
		fatalIfError(err, "failed to generate completions")
		fmt.Println(file)
	} else {
		sh, err := shell.Completions(forShell)
		fatalIfError(err, "failed to generate completions")
		fmt.Println(sh)
	}
}

// stdinPiped reports whether stdin is not a terminal.
func stdinPiped() bool {
	stat, err := os.Stdin.Stat()
	return err == nil && stat.Mode()&os.ModeCharDevice == 0
}

func findHome() string {
	h, err := antibodylib.Home()
	if err != nil {
		fatalf("could't get cache folder: %v", err)
	}
	return h
}

func fatalf(format string, args ...any) {
	log.Fatalf("error: "+format, args...)
}

func fatalIfError(err error, msg string) {
	if err != nil {
		fatalf("%s: %v", msg, err)
	}
}
