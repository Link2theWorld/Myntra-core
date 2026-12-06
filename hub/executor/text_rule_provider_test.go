package executor

import (
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTextRuleProviderLoadsFirstCIDRWithUTF8BOM(t *testing.T) {
	home := t.TempDir()
	oldHome := C.Path.HomeDir()
	C.SetHomeDir(home)
	t.Cleanup(func() { C.SetHomeDir(oldHome) })

	require.NoError(t, os.WriteFile(filepath.Join(home, "rules.txt"),
		[]byte("\uFEFF192.0.2.0/24\n198.51.100.0/24\n"), 0o600))
	cfg, err := config.Parse([]byte(`
rule-providers:
  local:
    type: file
    behavior: ipcidr
    format: text
    path: rules.txt
`))
	require.NoError(t, err)
	rules := cfg.RuleProviders["local"]
	require.NotNil(t, rules)
	t.Cleanup(func() { assert.NoError(t, rules.(io.Closer).Close()) })

	require.NoError(t, rules.Initial())
	for _, ip := range []string{"192.0.2.1", "198.51.100.1"} {
		assert.True(t, rules.Match(
			&C.Metadata{DstIP: netip.MustParseAddr(ip)}, C.RuleMatchHelper{},
		), "rule provider should match %s", ip)
	}
}
