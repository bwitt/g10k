package g10k

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPuppetfileModeWithConfigFile(t *testing.T) {
	remote, _ := newTestGitRemote(t)
	env := t.TempDir()
	t.Chdir(env)
	t.Setenv("g10k_cachedir", "")
	cache := filepath.Join(env, "cache")
	config := filepath.Join(env, "g10k.yaml")
	// the source has no remote, which is fine because sources are ignored in Puppetfile mode
	require.NoError(t, os.WriteFile(config, []byte("---\n:cachedir: '"+cache+"'\npurge_levels: ['deployment']\nsources:\n  example:\n    basedir: '/nonexistent'\n"), 0o600))
	path := filepath.Join(env, "Puppetfile")
	require.NoError(t, os.WriteFile(path, []byte("mod 'example', :git => '"+remote+"'\n"), 0o600))
	unmanaged := filepath.Join(env, "modules", "unmanaged")
	require.NoError(t, os.MkdirAll(unmanaged, 0o755))

	code, err := Run(Options{Quiet: true, PFMode: true, PFLocation: path, ConfigFile: config, ModuleDir: filepath.Join(env, "modules"), MaxWorker: 2, MaxExtractWorker: 2})
	require.NoError(t, err)
	require.Equal(t, 0, code)

	data, err := os.ReadFile(filepath.Join(env, "modules", "example", "file.txt"))
	require.NoError(t, err)
	require.Equal(t, "init", string(data))
	mirrors, err := os.ReadDir(filepath.Join(cache, "modules"))
	require.NoError(t, err)
	require.Len(t, mirrors, 1)
	// purge_levels from the config file has no puppetfile level, so unmanaged modules are kept
	require.DirExists(t, unmanaged)
}
