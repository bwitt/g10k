//go:build unix

package acceptance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPuppetfileKeywordSyntax(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	m, commits := newModuleRepo(e, "mymod")
	cr := singleEnvControlRepo(e, "mod 'acme-mymod',\n  git: '"+m.dir+"',\n  commit: '"+commits["a"]+"' # 1.0.0\n", nil)
	cfg := e.config(cr.dir, unreachableForge, "")

	e.mustRun("-config", cfg)
	assert.Equal(t, "a\n", readFile(t, filepath.Join(e.env("example_main"), "modules", "mymod", "VERSION")))
}

func TestInvalidPuppetfileOnOneBranch(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	m, _ := newModuleRepo(e, "mymod")
	cr := singleEnvControlRepo(e, "mod 'mymod', :git => '"+m.dir+"'\n", nil)
	cr.branch("broken", "main")
	cr.write("Puppetfile", "mod 'mymod', :git => '"+m.dir+"', :nonsense => 'x'\n")
	cr.commit("broken Puppetfile")
	cr.checkout("main")
	cfg := e.config(cr.dir, unreachableForge, "")

	res := e.run("-config", cfg)
	assert.Equal(t, 1, res.code, res.output())
	assert.Contains(t, res.stderr, "example_broken", res.output())
	assert.FileExists(t, filepath.Join(e.env("example_main"), "modules", "mymod", "manifests", "init.pp"), res.output())
}

// stubPuppet writes a puppet executable that logs its arguments after sleeping, and returns its path and log file.
func stubPuppet(e *testEnv, sleep string) (string, string) {
	log := filepath.Join(e.root, "puppet.log")
	puppet := e.writeFile("bin/puppet", "#!/bin/sh\nsleep "+sleep+"\necho \"$@\" >> '"+log+"'\n")
	require.NoError(e.t, os.Chmod(puppet, 0o755))
	return puppet, log
}

func TestGenerateTypes(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	cr, _ := newControlRepo(e)
	puppet, log := stubPuppet(e, "2")
	puppetConf := e.writeFile("puppet.conf", "")
	// puppet generate types takes longer than the git and Forge timeout
	cfg := e.config(cr.dir, unreachableForge, `timeout: 1
deploy:
  generate_types: true
  puppet_path: '`+puppet+`'
  puppet_conf: '`+puppetConf+`'`)

	e.mustRun("-config", cfg, "-branch", "main")
	assert.Equal(t, "generate types --environment example_main --environmentpath "+e.basedir+" --config "+puppetConf+"\n", readFile(t, log))
}

func TestResourceTypesPurgeLevel(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	cr := singleEnvControlRepo(e, emptyPuppetfile, map[string]string{"data/common.yaml": "a: 1\n"})
	cfg := e.config(cr.dir, unreachableForge, `deploy:
  purge_levels: ['deployment', 'puppetfile', 'environment', 'resource_types']`)
	resourceType := filepath.Join(e.env("example_main"), ".resource_types", "mytype.pp")

	e.mustRun("-config", cfg)
	e.writeFile(resourceType, "# generated\n")
	cr.write("data/common.yaml", "a: 2\n")
	cr.commit("change")
	e.mustRun("-config", cfg)
	assert.Equal(t, "a: 2\n", readFile(t, filepath.Join(e.env("example_main"), "data", "common.yaml")))
	assert.FileExists(t, resourceType)
}

func TestExtractUmask(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	forge := newFakeForge(t)
	forge.publish("acme-forgemod", "1.0.0")
	m, _ := newModuleRepo(e, "gitmod")
	cr := singleEnvControlRepo(e, "mod 'acme/forgemod', '1.0.0'\nmod 'gitmod', :git => '"+m.dir+"'\n", nil)
	cfg := e.config(cr.dir, forge.url(), `deploy:
  extract_umask: '027'`)

	e.mustRun("-config", cfg)
	modules := filepath.Join(e.env("example_main"), "modules")
	require.NoError(t, filepath.Walk(modules, func(path string, info os.FileInfo, err error) error {
		require.NoError(t, err)
		if path != modules {
			assert.Zero(t, info.Mode().Perm()&0o027, "%s has mode %s", path, info.Mode())
		}
		return nil
	}))
}

func TestCheck4UpdateGitTag(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	m, _ := newModuleRepo(e, "mymod")
	e.writeFile(filepath.Join(e.work, "Puppetfile"), "mod 'mymod', :git => '"+m.dir+"', :tag => '1.0.0'\n")

	e.mustRun("-puppetfile")
	res := e.run("-puppetfile", "-check4update")
	assert.Equal(t, 1, res.code, res.output())
	assert.Contains(t, res.stdout, "latest tag: 2.0.0 currently pinned: 1.0.0", res.output())
	assert.Equal(t, "a\n", readFile(t, filepath.Join(e.work, "modules", "mymod", "VERSION")))
}

func TestCheck4UpdateEmptyCache(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	forge := newFakeForge(t)
	forge.publish("acme-pinned", "1.0.0")
	forge.publish("acme-pinned", "1.1.0")
	e.writeFile(filepath.Join(e.work, "Puppetfile"), "forge.baseUrl "+forge.url()+"\nmod 'acme/pinned', '1.0.0'\n")

	res := e.run("-puppetfile", "-check4update", "-info")
	assert.Equal(t, 1, res.code, res.output())
	assert.Empty(t, res.stderr, res.output())
	assert.Contains(t, res.stdout, "Need to sync", res.output())
	assert.Zero(t, forge.downloadCount("acme-pinned", "1.0.0")+forge.downloadCount("acme-pinned", "1.1.0"))
	assert.NoDirExists(t, filepath.Join(e.work, "modules"))
}

func TestGitArchiveError(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	m := e.newRepo("lfsmod")
	m.write(".gitattributes", "*.bin filter=broken\n")
	m.write("files/blob.bin", "pointer\n")
	m.commit("init")
	cr := singleEnvControlRepo(e, "mod 'lfsmod', :git => '"+m.dir+"'\n", nil)
	cfg := e.config(cr.dir, unreachableForge, "")
	// a smudge filter that fails like git-lfs does without its objects
	e.extraEnv = []string{
		"GIT_CONFIG_COUNT=4",
		"GIT_CONFIG_KEY_2=filter.broken.smudge", "GIT_CONFIG_VALUE_2=echo smudge filter failed >&2; exit 1",
		"GIT_CONFIG_KEY_3=filter.broken.required", "GIT_CONFIG_VALUE_3=true",
	}

	res := e.run("-config", cfg)
	assert.Equal(t, 1, res.code, res.output())
	assert.True(t, strings.Contains(res.stderr, "smudge filter failed"), res.output())
}
