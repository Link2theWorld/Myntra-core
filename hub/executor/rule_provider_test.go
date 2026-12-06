package executor

import (
	"io"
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
