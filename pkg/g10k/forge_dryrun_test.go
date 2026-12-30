package g10k

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestForgeCheck4UpdateWithoutCache runs -check4update for a pinned and an unpinned Forge module with an empty
// cache, which must report both modules without downloading anything (#184).
func TestForgeCheck4UpdateWithoutCache(t *testing.T) {
	var downloads atomic.Int32
	forge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v3/files/") {
			downloads.Add(1)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"current_release": {"version": "2.0.0", "file_md5": "x", "file_size": 1}}`))
	}))
	defer forge.Close()

	tmp := t.TempDir()
	rt := NewRuntime(Options{Quiet: true, DryRun: true, Check4Update: true})
	rt.Config.ForgeCacheDir = filepath.Join(tmp, "cache", "forge")
	rt.Config.ForgeBaseURL = forge.URL
	rt.Config.Timeout = 5
	rt.Config.Maxworker = 2
	moduleDir := filepath.Join(tmp, "modules")

	modules := map[string]ForgeModule{
		"puppetlabs/pinned":   {author: "puppetlabs", name: "pinned", version: "1.0.0", baseURL: forge.URL},
		"puppetlabs/unpinned": {author: "puppetlabs", name: "unpinned", version: "present", baseURL: forge.URL},
	}
	rt.resolveForgeModules(modules)
	for _, fm := range modules {
		rt.syncForgeToModuleDir(fm.name, fm, moduleDir, "env")
	}

	require.Zero(t, downloads.Load(), "-check4update must not download Forge modules")
	require.Equal(t, 2, rt.NeedSyncForgeCount)
	require.NoDirExists(t, rt.Config.ForgeCacheDir)
	_, err := os.Stat(moduleDir)
	require.True(t, os.IsNotExist(err), "-check4update must not create %s", moduleDir)
}
