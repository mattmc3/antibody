package bundle

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mattmc3/antibody/internal/config"
	. "github.com/mattmc3/antibody/internal/expect"
)

func deferPlugin(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	Expect(t, NoError(os.WriteFile(filepath.Join(dir, "p.plugin.zsh"), []byte(""), 0o644)))
	return dir
}

func TestDeferOptions(t *testing.T) {
	dir := deferPlugin(t)
	b, err := New(home(t), dir+` kind:defer defer-options:"-t 1 -m"`)
	Expect(t, NoError(err))
	result, err := b.Get()
	Expect(t, NoError(err))
	Expect(t, Contains(result, `zsh-defer -t 1 -m source "`))
}

func TestDeferOptionsConfigDefault(t *testing.T) {
	cfgDir := t.TempDir()
	Expect(t, NoError(os.MkdirAll(filepath.Join(cfgDir, "antibody"), 0o755)))
	Expect(t, NoError(os.WriteFile(filepath.Join(cfgDir, "antibody", "antibody.toml"), []byte("[defer]\noptions = \"-a\"\n"), 0o644)))
	t.Cleanup(func() {
		_, err := config.Load()
		Expect(t, NoError(err))
	})
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	_, err := config.Load()
	Expect(t, NoError(err))

	dir := deferPlugin(t)
	for line, want := range map[string]string{
		dir + " kind:defer":                      `zsh-defer -a source "`,
		dir + ` kind:defer defer-options:"-t 2"`: `zsh-defer -t 2 source "`,
	} {
		b, err := New(home(t), line)
		Expect(t, NoError(err))
		result, err := b.Get()
		Expect(t, NoError(err))
		Expect(t, Contains(result, want), line)
	}
}
