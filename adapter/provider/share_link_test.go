package provider

import (
	"encoding/base64"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/component/ech"
	"github.com/metacubex/mihomo/component/resource"

	"github.com/stretchr/testify/require"
)

func TestHysteria2ShareLinkProviderPreservesECH(t *testing.T) {
	// A config with "+" and "/" differs in the URL alphabet and when left unescaped.
	var config string
	for !strings.Contains(config, "+") || !strings.Contains(config, "/") {
		var err error
		config, _, err = ech.GenECHConfig("public.example")
		require.NoError(t, err)
	}
	list, err := base64.StdEncoding.DecodeString(config)
	require.NoError(t, err)

	link := func(host, rawQuery string) string {
		u := url.URL{Scheme: "hysteria2", User: url.User("example-password"), Host: host + ":443", Path: "/", RawQuery: rawQuery}
		return u.String()
	}
	links := []struct {
		link    string
		server  string
		echOpts any
	}{
		{link("plain.example", ""), "plain.example", nil},
		{link("standard.example", url.Values{"ech": {config}}.Encode()), "standard.example",
			map[string]any{"enable": true, "config": config}},
		{link("url-safe.example", "ech="+base64.RawURLEncoding.EncodeToString(list)), "url-safe.example",
			map[string]any{"enable": true, "config": config}},
		{link("unescaped.example", "ech="+config), "unescaped.example",
			map[string]any{"enable": true, "config": config}},
		{link("invalid.example", "ech=not*base64"), "invalid.example", nil},
	}
	var subscription strings.Builder
	for _, l := range links {
		subscription.WriteString(l.link + "\n")
	}
	path := filepath.Join(t.TempDir(), "subscription")
	require.NoError(t, os.WriteFile(path, []byte(subscription.String()), 0o600))

	parser, err := NewProxiesParser("subscription", nil, "", "", "", "", overrideSchema{}, "")
	require.NoError(t, err)
	p, err := NewProxySetProvider("subscription", 0, nil, parser, resource.NewFileVehicle(path),
		NewHealthCheck(nil, "", 0, 0, true, nil))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, p.Close()) })
	require.NoError(t, p.Update())
	proxies := p.Proxies()
	require.Len(t, proxies, len(links))
	mapping := map[string]any{"type": "file", "path": path}

	for i, want := range links {
		proxy, err := ProxyMapping(p, mapping, proxies[i].Name())
		require.NoError(t, err)
		require.Equal(t, want.server, proxy["server"])
		if want.echOpts == nil {
			require.NotContains(t, proxy, "ech-opts", want.link)
		} else {
			require.Equal(t, want.echOpts, proxy["ech-opts"], want.link)
		}
	}
}
