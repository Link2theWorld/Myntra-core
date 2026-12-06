package executor

import (
	"context"
	"fmt"
	"net/netip"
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

func TestFakeIPRestartKeepsWidenedRangeMappings(t *testing.T) {
	testPersistentFakeIP(t, func(phase string, load func(string), query func(string) string) {
		const wider = "198.18.0.0/28"
		const retained = "retained.example"
		const retainedIP = "198.18.0.12"
		if phase == "widen" {
			load("198.18.0.8/29")
			require.Equal(t, retainedIP, query(retained))
			load(wider)
			require.Equal(t, retainedIP, query(retained))
			require.Equal(t, "198.18.0.4", query("before-restart.example"))
			Shutdown()
			return
		}

		load(wider)
		require.Equal(t, retainedIP, query(retained))
		for i := 5; i <= 11; i++ {
			require.Equal(t, fmt.Sprintf("198.18.0.%d", i), query(fmt.Sprintf("new%d.example", i)))
		}
		require.Equal(t, "198.18.0.13", query("after-restart.example"))
		host, found := resolver.FindHostByIP(netip.MustParseAddr(retainedIP))
		require.True(t, found)
		require.Equal(t, retained, host)
	}, "widen", "restart")
}

func TestFakeIPRestartRightAfterWideningKeepsMappings(t *testing.T) {
	testPersistentFakeIP(t, func(phase string, load func(string), query func(string) string) {
		const wider = "198.18.0.0/28"
		const retained = "retained.example"
		const retainedIP = "198.18.0.12"
		if phase == "widen" {
			load("198.18.0.8/29")
			require.Equal(t, retainedIP, query(retained))
			// stopping before the wider range hands anything out saves a cursor it never allocates
			load(wider)
			Shutdown()
			return
		}

		load(wider)
		for i := 4; i <= 11; i++ {
			require.Equal(t, fmt.Sprintf("198.18.0.%d", i), query(fmt.Sprintf("new%d.example", i)))
		}
		require.Equal(t, "198.18.0.13", query("after-restart.example"))
		host, found := resolver.FindHostByIP(netip.MustParseAddr(retainedIP))
		require.True(t, found)
		require.Equal(t, retained, host)
	}, "widen", "restart")
}

func TestFakeIPRestartAfterNarrowingFullPool(t *testing.T) {
	testPersistentFakeIP(t, func(phase string, load func(string), query func(string) string) {
		const narrow = "198.18.0.8/29"
		const wide = "198.18.0.0/28"
		switch phase {
		case "widen":
			load(narrow)
			for i := 12; i <= 14; i++ {
				require.Equal(t, fmt.Sprintf("198.18.0.%d", i), query(fmt.Sprintf("initial%d.example", i)))
			}
			load(wide)
			for i := 4; i <= 8; i++ {
				require.Equal(t, fmt.Sprintf("198.18.0.%d", i), query(fmt.Sprintf("new%d.example", i)))
			}
			Shutdown()
		case "fill":
			load(wide)
			for i := 9; i <= 11; i++ {
				require.Equal(t, fmt.Sprintf("198.18.0.%d", i), query(fmt.Sprintf("new%d.example", i)))
			}
			// Widening again restores the last saved cursor but keeps the newer mappings.
			load("198.18.0.0/27")
			Shutdown()
		case "narrow":
			load(narrow)
			require.Equal(t, "198.18.0.12", query("initial12.example"))
			require.Equal(t, "198.18.0.12", query("after-narrowing.example"))
		}
	}, "widen", "fill", "narrow")
}

func testPersistentFakeIP(t *testing.T, run func(phase string, load func(string), query func(string) string), phases ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	const homeEnv = "MIHOMO_TEST_FAKEIP_WIDEN_HOME"
	const phaseEnv = "MIHOMO_TEST_FAKEIP_WIDEN_PHASE"
	phase := os.Getenv(phaseEnv)
	if phase == "" {
		home := t.TempDir()
		for _, phase := range phases {
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.timeout=8s")
			cmd.Env = append(os.Environ(), homeEnv+"="+home, phaseEnv+"="+phase)
			output, err := cmd.CombinedOutput()
			require.NoError(t, err, "%s: %s", phase, output)
		}
		return
	}

	C.SetHomeDir(os.Getenv(homeEnv))
	load := func(prefix string) {
		t.Helper()
		cfg, err := config.Parse([]byte(fmt.Sprintf("profile:\n  store-fake-ip: true\ndns:\n  enable: true\n  enhanced-mode: fake-ip\n  fake-ip-range: %s\n", prefix)))
		require.NoError(t, err)
		updateDNS(cfg.DNS, false)
	}
	query := func(name string) string {
		t.Helper()
		msg, err := resolver.DefaultService.ServeMsg(ctx, new(D.Msg).SetQuestion(name+".", D.TypeA))
		require.NoError(t, err)
		require.Len(t, msg.Answer, 1)
		record, ok := msg.Answer[0].(*D.A)
		require.True(t, ok)
		return record.A.String()
	}
	require.NotNil(t, cachefile.Cache().DB)
	t.Cleanup(func() { require.NoError(t, cachefile.Cache().Close()) })

	run(phase, load, query)
}
