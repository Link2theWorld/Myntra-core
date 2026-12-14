package provider

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/metacubex/mihomo/component/ech"
	"github.com/metacubex/mihomo/component/resource"

	"github.com/stretchr/testify/require"
)

func TestHysteria2ShareLinkProviderPreservesECH(t *testing.T) {
	config, _, err := ech.GenECHConfig("public.example")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "subscription")
	link := url.URL{
		Scheme: "hysteria2",
		User:   url.User("example-password"),
		Host:   "private.example:443",
		Path:   "/",
	}
	plain := link.String()
	link.Host = "other.example:443"
	link.RawQuery = url.Values{"ech": {config}}.Encode()
	require.NoError(t, os.WriteFile(path, []byte(plain+"\n"+link.String()+"\n"), 0o600))

	parser, err := NewProxiesParser("subscription", nil, "", "", "", "", overrideSchema{}, "")
	require.NoError(t, err)
	p, err := NewProxySetProvider("subscription", 0, nil, parser, resource.NewFileVehicle(path),
		NewHealthCheck(nil, "", 0, 0, true, nil))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, p.Close()) })
	require.NoError(t, p.Update())
	proxies := p.Proxies()
	require.Len(t, proxies, 2)
	mapping := map[string]any{"type": "file", "path": path}

	plainProxy, err := ProxyMapping(p, mapping, proxies[0].Name())
	require.NoError(t, err)
	require.Equal(t, "private.example", plainProxy["server"])
	require.NotContains(t, plainProxy, "ech-opts")

	echProxy, err := ProxyMapping(p, mapping, proxies[1].Name())
	require.NoError(t, err)
	require.Equal(t, "other.example", echProxy["server"])
	require.Equal(t, map[string]any{"enable": true, "config": config}, echProxy["ech-opts"])
}
