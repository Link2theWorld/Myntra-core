package outboundgroup

import (
	"testing"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"

	"github.com/stretchr/testify/require"
)

type fallbackTestProxy struct {
	C.Proxy
	alive bool
}

func (p *fallbackTestProxy) AliveForTestUrl(string) bool { return p.alive }

func TestFallbackPicksFirstHealthyProxyAfterPinFails(t *testing.T) {
	offline := &fallbackTestProxy{Proxy: namedProxy("offline")}
	preferred := &fallbackTestProxy{Proxy: namedProxy("preferred"), alive: true}
	pinned := &fallbackTestProxy{Proxy: namedProxy("pinned"), alive: true}
	last := &fallbackTestProxy{Proxy: namedProxy("last"), alive: true}
	group, err := NewFallback(
		GroupCommonOption{Name: "fallback", URL: "https://example.test/"},
		FallbackOption{},
		namedProxy("COMPATIBLE"),
		[]P.ProxyProvider{&fakeProvider{name: "p", proxies: []C.Proxy{offline, preferred, pinned, last}}},
	)
	require.NoError(t, err)
	require.NoError(t, group.Set(pinned.Name()))
	require.Equal(t, pinned.Name(), group.Now())

	pinned.alive = false
	require.Equal(t, preferred.Name(), group.Unwrap(&C.Metadata{}, true).Name())
	require.Empty(t, group.selected)
}

func TestFallbackSkipsDeadProxiesWhileThePinIsMissing(t *testing.T) {
	offline := &fallbackTestProxy{Proxy: namedProxy("offline")}
	online := &fallbackTestProxy{Proxy: namedProxy("online"), alive: true}
	group, err := NewFallback(
		GroupCommonOption{Name: "fallback", URL: "https://example.test/"},
		FallbackOption{},
		namedProxy("COMPATIBLE"),
		[]P.ProxyProvider{&fakeProvider{name: "p", proxies: []C.Proxy{offline, online}}},
	)
	require.NoError(t, err)
	group.ForceSet("renamed by a subscription update")

	require.Equal(t, online.Name(), group.Unwrap(&C.Metadata{}, true).Name())
	require.Equal(t, "renamed by a subscription update", group.selected)
}
