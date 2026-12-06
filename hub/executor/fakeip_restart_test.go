package executor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/profile/cachefile"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	D "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

func TestFakeIPRestartWithNarrowerRange(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	const homeEnv = "MIHOMO_TEST_FAKEIP_RESTART_HOME"
	const phaseEnv = "MIHOMO_TEST_FAKEIP_RESTART_PHASE"
	home := os.Getenv(homeEnv)
	phase := os.Getenv(phaseEnv)
	if phase == "" {
		home := t.TempDir()
		for _, phase := range []string{"seed", "unchanged", "narrowed"} {
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFakeIPRestartWithNarrowerRange$", "-test.timeout=10s")
			cmd.Env = append(os.Environ(), homeEnv+"="+home, phaseEnv+"="+phase)
			output, err := cmd.CombinedOutput()
			require.NoError(t, err, "%s: %s", phase, output)
		}
		return
	}

	C.SetHomeDir(home)
	prefix := "198.18.0.0/24"
	if phase == "narrowed" {
		prefix = "198.18.0.128/25"
	}
	cfg, err := config.Parse([]byte(fmt.Sprintf("profile:\n  store-fake-ip: true\ndns:\n  enable: true\n  enhanced-mode: fake-ip\n  fake-ip-range: %s\n", prefix)))
	require.NoError(t, err)
	require.NotNil(t, cachefile.Cache().DB)
	t.Cleanup(func() { require.NoError(t, cachefile.Cache().Close()) })
	updateDNS(cfg.DNS, false)

	query := func(name string) string {
		t.Helper()
		msg, err := resolver.DefaultService.ServeMsg(ctx, new(D.Msg).SetQuestion(name+".", D.TypeA))
		require.NoError(t, err)
		require.Len(t, msg.Answer, 1)
		record, ok := msg.Answer[0].(*D.A)
		require.True(t, ok)
		return record.A.String()
	}

	switch phase {
	case "seed":
		var ip string
		for i := 0; i <= 124; i++ {
			ip = query(fmt.Sprintf("seed%d.example", i))
		}
		require.Equal(t, "198.18.0.128", ip)
		Shutdown()
	case "unchanged":
		require.Equal(t, "198.18.0.128", query("seed124.example"))
		require.Equal(t, "198.18.0.129", query("new.example"))
	case "narrowed":
		require.Equal(t, "198.18.0.132", query("narrowed.example"))
	}
}
