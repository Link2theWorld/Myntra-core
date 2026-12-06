package executor

import (
	"context"
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/config"
	D "github.com/miekg/dns"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFakeIPReloadWiderRangeKeepsAssignedAddresses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	load := func(t *testing.T, prefix string) {
		t.Helper()
		cfg, err := config.Parse([]byte(fmt.Sprintf("dns:\n  enable: true\n  enhanced-mode: fake-ip\n  fake-ip-range: %s\n", prefix)))
		require.NoError(t, err)
		updateDNS(cfg.DNS, false)
	}
	query := func(t *testing.T, name string) netip.Addr {
		t.Helper()
		type result struct {
			msg *D.Msg
			err error
		}
		service := resolver.DefaultService
		done := make(chan result, 1)
		go func() {
			msg, err := service.ServeMsg(ctx, new(D.Msg).SetQuestion(name+".", D.TypeA))
			done <- result{msg, err}
		}()

		var reply result
		select {
		case reply = <-done:
		case <-ctx.Done():
			t.Fatalf("DNS lookup for %s: %v", name, ctx.Err())
		}
		require.NoError(t, reply.err)
		require.Len(t, reply.msg.Answer, 1)
		record, ok := reply.msg.Answer[0].(*D.A)
		require.True(t, ok)
		ip, ok := netip.AddrFromSlice(record.A)
		require.True(t, ok)
		return ip.Unmap()
	}

	for _, tc := range []struct{ old, next string }{
		{"198.18.0.0/24", "198.18.0.0/23"},
		{"198.18.0.8/29", "198.18.0.0/28"},
	} {
		t.Run(tc.old, func(t *testing.T) {
			t.Cleanup(func() { updateDNS(&config.DNS{}, false) })
			load(t, tc.old)
			const oldName = "retained.example"
			oldIP := query(t, oldName)

			load(t, tc.next)
			require.Equal(t, oldIP, query(t, oldName))
			for i := 0; i < 10; i++ {
				name := fmt.Sprintf("new%d.example", i)
				assert.NotEqual(t, oldIP, query(t, name), "%s reused %s", name, oldIP)
			}
			host, found := resolver.DefaultHostMapper.FindHostByIP(oldIP)
			require.True(t, found)
			require.Equal(t, oldName, host)
			if tc.next == "198.18.0.0/28" {
				require.NotEqual(t, oldIP, query(t, "overflow.example"))
			}
		})
	}
}
