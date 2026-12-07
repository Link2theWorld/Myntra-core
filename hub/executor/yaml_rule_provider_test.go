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

func TestFileRuleProviderLoadsYAMLFlowLists(t *testing.T) {
	home := t.TempDir()
	oldHome := C.Path.HomeDir()
	C.SetHomeDir(home)
	t.Cleanup(func() { C.SetHomeDir(oldHome) })

	for _, tc := range []struct{ name, content string }{
		{"block", "payload:\n  - first.example\n  - second.example\n"},
		{"flow without final newline", "payload: [first.example, second.example]"},
		{"flow with final newline", "payload: [first.example, second.example]\n"},
		{"multiline flow", "rules: [\n  first.example,\n  second.example\n]\n"},
		{"flow on next line", "payload:\n  [first.example, second.example]\n"},
		{"multiline flow after comment", "rules:\n  # comment\n  [\n    first.example,\n    second.example\n  ]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(filepath.Join(home, "rules.yaml"),
				[]byte(tc.content), 0o600))
			cfg, err := config.Parse([]byte(`
rule-providers:
  local:
    type: file
    behavior: domain
    format: yaml
    path: rules.yaml
`))
			require.NoError(t, err)
			rules := cfg.RuleProviders["local"]
			require.NotNil(t, rules)
			t.Cleanup(func() { assert.NoError(t, rules.(io.Closer).Close()) })

			require.NoError(t, rules.Initial())
			assert.Equal(t, 2, rules.Count())
			for _, host := range []string{"first.example", "second.example"} {
				assert.True(t, rules.Match(&C.Metadata{Host: host}, C.RuleMatchHelper{}),
					"rule provider should match %s", host)
			}
		})
	}
}
