package outboundgroup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/provider"
	"github.com/metacubex/mihomo/component/resource"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"

	"github.com/stretchr/testify/require"
)

type urlTestProviderProbe struct {
	C.Proxy
	delay uint16
}

func (p *urlTestProviderProbe) AliveForTestUrl(string) bool       { return true }
func (p *urlTestProviderProbe) LastDelayForTestUrl(string) uint16 { return p.delay }

func TestURLTestKeepsReplacementWithinTolerance(t *testing.T) {
	testURLTestProviderUpdate(t, 10002, 90)
}

func TestURLTestKeepsToleranceAfterProviderRefresh(t *testing.T) {
	testURLTestProviderUpdate(t, 10001, 90)
}

func testURLTestProviderUpdate(t *testing.T, newFirstPort int, newSecondDelay uint16) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "proxies.json")
	write := func(firstPort, secondPort int) {
		t.Helper()
		data := fmt.Sprintf(`{"proxies":[
			{"name":"first","type":"socks5","server":"127.0.0.1","port":%d},
			{"name":"second","type":"socks5","server":"127.0.0.1","port":%d}
		]}`, firstPort, secondPort)
		require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
	}
	parse := func(data []byte) ([]C.Proxy, error) {
		var cfg provider.ProxySchema
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, err
		}
		var proxies []C.Proxy
		for _, item := range cfg.Proxies {
			proxy, err := adapter.ParseProxy(item)
			if err != nil {
				return nil, err
			}
			delay := uint16(100)
			switch proxy.Addr() {
			case "127.0.0.1:10003":
				delay = 120
			case "127.0.0.1:10004":
				delay = newSecondDelay
			}
			proxies = append(proxies, &urlTestProviderProbe{Proxy: proxy, delay: delay})
		}
		return proxies, nil
	}
	p, err := provider.NewProxySetProvider("subscription", 0, nil, parse,
		resource.NewFileVehicle(path), provider.NewHealthCheck(nil, "", 0, 0, true, nil))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, p.Close()) })

	write(10001, 10003)
	require.NoError(t, p.Update())
	group, err := NewURLTest(
		GroupCommonOption{Name: "auto", URL: "https://example.test/"},
		URLTestOption{Tolerance: 30},
		namedProxy("COMPATIBLE"),
		[]P.ProxyProvider{p},
	)
	require.NoError(t, err)
	pick := func() C.Proxy { return group.Unwrap(&C.Metadata{}, true) }
	original := pick()
	require.Equal(t, "127.0.0.1:10001", original.Addr())

	write(newFirstPort, 10004)
	require.NoError(t, p.Update())
	replacement := group.Proxies()[0]
	require.NotSame(t, original, replacement)
	require.Equal(t, fmt.Sprintf("127.0.0.1:%d", newFirstPort), replacement.Addr())
	group.fastSingle.Reset()
	selected := pick()
	require.Equal(t, "first", selected.Name())
	require.Equal(t, replacement.Addr(), selected.Addr())
	require.Same(t, replacement, selected)
}
