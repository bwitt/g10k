package g10k

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolvePuppetfileBranchWithPinnedRef(t *testing.T) {
	remote, commit := newTestGitRemote(t)
	pinned := runGit(t, remote, "rev-parse", "main")
	commit("main")

	rt := tarballTestRuntime(t, Options{Quiet: true})
	rt.Config.ModulesCacheDir = filepath.Join(t.TempDir(), "modules")
	require.NoError(t, os.MkdirAll(rt.Config.ModulesCacheDir, 0o755))
	env := t.TempDir()
	pf := parseTestTarballPuppetfile(t, rt, env, "mod 'example', :git => '"+remote+"', :branch => 'main', :ref => '"+pinned+"'\n")
	require.NoError(t, rt.resolvePuppetfile(map[string]Puppetfile{"main": pf}))

	data, err := os.ReadFile(filepath.Join(env, "modules", "example", "file.txt"))
	require.NoError(t, err)
	require.Equal(t, "init", string(data))
}
