package executor

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileRuleProviderKeepsFallbackOnReadError(t *testing.T) {
	home := t.TempDir()
	oldHome := C.Path.HomeDir()
	C.SetHomeDir(home)
	t.Cleanup(func() { C.SetHomeDir(oldHome) })

	const name = "local"
	const fallback = "fallback.example"
	const fileRule = "loaded.example"
	path := filepath.Join(home, "local.txt")

	for _, directory := range []bool{true, false} {
		caseName := "file"
		if directory {
			caseName = "directory"
		}
		t.Run(caseName, func(t *testing.T) {
			if directory {
				require.NoError(t, os.Mkdir(path, 0o755))
			} else {
				require.NoError(t, os.WriteFile(path, []byte(fileRule+"\n"), 0o600))
			}
			t.Cleanup(func() { require.NoError(t, os.Remove(path)) })

			cfg, err := config.Parse([]byte(`
rule-providers:
  local:
    type: file
    behavior: domain
    format: text
    path: local.txt
    payload:
      - fallback.example
`))
			require.NoError(t, err)
			rules := cfg.RuleProviders[name]
			require.NotNil(t, rules)
			t.Cleanup(func() { assert.NoError(t, rules.(io.Closer).Close()) })
			match := func(host string) bool {
				return rules.Match(&C.Metadata{Host: host}, C.RuleMatchHelper{})
			}
			require.True(t, match(fallback))

			err = rules.Initial()
			if directory {
				var pathErr *os.PathError
				assert.ErrorAs(t, err, &pathErr)
				assert.True(t, match(fallback), "fallback should survive the file read failure")
			} else {
				require.NoError(t, err)
				assert.True(t, match(fileRule))
				assert.False(t, match(fallback))
			}
		})
	}
}

func TestRuleProviderFallsBackAfterBundleReadError(t *testing.T) {
	home := t.TempDir()
	oldHome, oldBundleName := C.Path.HomeDir(), C.BundleMRSName
	C.SetHomeDir(home)
	t.Cleanup(func() {
		C.SetHomeDir(oldHome)
		C.BundleMRSName = oldBundleName
	})

	// 7z archive containing rules/ and rules/domains.txt ("bundled.example\n").
	const archive = "N3q8ryccAAPKIn5IlAAAAAAAAAAhAAAAAAAAAEYL7KsAMR1J/7yuz3ucyKoXklYUeCDpWi3//6dWAAAAAIEzB64Pz7XvEA/r6p4BDWIDjdNMQj8OdlN5KmjrCHtJS2hxgixz3bJcJPbQNs2uR5NntD1qPZYGnOIQIGCB1zHbV/EHzn9EuTjcMQfGouXxzuRt7Su/dyxX6aNAGmr8Kyze0cJAAz55UOKCHvba06K8///NyoAAFwYbAQl5AAcLAQABIwMBAQVdAACAAAyApQoBkIjIHAAA"
	data, err := base64.StdEncoding.DecodeString(archive)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(home, "BundleMRS.7z"), data, 0o600))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "remote.example\n")
	}))
	t.Cleanup(server.Close)

	for _, tc := range []struct {
		name, entry, match string
	}{
		{"directory", "rules", "remote.example"},
		{"file", "rules/domains.txt", "bundled.example"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cachePath := tc.name + ".txt"
			cfg, err := config.Parse([]byte(fmt.Sprintf(`
rule-providers:
  bundled:
    type: http
    behavior: domain
    format: text
    path: %s
    url: %s
    path-in-bundle: %s
`, cachePath, server.URL, tc.entry)))
			require.NoError(t, err)
			rules := cfg.RuleProviders["bundled"]
			t.Cleanup(func() { assert.NoError(t, rules.(io.Closer).Close()) })

			require.NoError(t, rules.Initial())
			assert.True(t, rules.Match(&C.Metadata{Host: tc.match}, C.RuleMatchHelper{}))
			cached, err := os.ReadFile(filepath.Join(home, cachePath))
			require.NoError(t, err)
			assert.Equal(t, tc.match+"\n", string(cached))
		})
	}
}
