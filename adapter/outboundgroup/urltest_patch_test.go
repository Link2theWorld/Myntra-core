package outboundgroup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"

	"github.com/stretchr/testify/require"
)

type measuredURLTestProxy struct {
	C.Proxy
	delay uint16
}

func (p *measuredURLTestProxy) AliveForTestUrl(string) bool       { return true }
func (p *measuredURLTestProxy) LastDelayForTestUrl(string) uint16 { return p.delay }

type measuredURLTestProvider struct {
	fakeProvider
	check func()
}

func (p *measuredURLTestProvider) HealthCheck() { p.check() }

func TestURLTestKeepsFirstProxyWithinTolerance(t *testing.T) {
	first := &measuredURLTestProxy{Proxy: namedProxy("first"), delay: 100}
	second := &measuredURLTestProxy{Proxy: namedProxy("second"), delay: 120}
	p := &measuredURLTestProvider{
		fakeProvider: fakeProvider{name: "p", proxies: []C.Proxy{first, second}},
		check:        func() { second.delay = 90 },
	}
	group, err := NewURLTest(
		GroupCommonOption{Name: "auto", URL: "https://example.test/"},
		URLTestOption{Tolerance: 30},
		namedProxy("COMPATIBLE"),
		[]P.ProxyProvider{p},
	)
	require.NoError(t, err)
	pick := func() string { return group.Unwrap(&C.Metadata{}, true).Name() }
	require.Equal(t, "first", pick())

	group.healthCheck()
	require.Equal(t, "first", pick(), "10 ms improvement is within the 30 ms tolerance")

	p.check = func() { second.delay = 60 }
	group.healthCheck()
	require.Equal(t, "second", pick(), "40 ms improvement exceeds the 30 ms tolerance")
}

type refreshableProvider struct {
	fakeProvider
	version uint32
}

func (p *refreshableProvider) Version() uint32 { return p.version }

func sameNamedURLTest(t *testing.T, a, b *refreshableProvider) func() C.Proxy {
	t.Helper()
	group, err := NewURLTest(
		GroupCommonOption{Name: "auto", URL: "https://example.test/"},
		URLTestOption{Tolerance: 30},
		namedProxy("COMPATIBLE"),
		[]P.ProxyProvider{a, b},
	)
	require.NoError(t, err)
	return func() C.Proxy {
		group.fastSingle.Reset()
		return group.Unwrap(&C.Metadata{}, true)
	}
}

func TestURLTestKeepsItsPickAmongSameNamedProxies(t *testing.T) {
	near := &measuredURLTestProxy{Proxy: namedProxy("hk"), delay: 100}
	far := &measuredURLTestProxy{Proxy: namedProxy("hk"), delay: 110}
	pick := sameNamedURLTest(t,
		&refreshableProvider{fakeProvider: fakeProvider{name: "a", proxies: []C.Proxy{near}}, version: 1},
		&refreshableProvider{fakeProvider: fakeProvider{name: "b", proxies: []C.Proxy{far}}, version: 1},
	)
	require.Same(t, near, pick())
	require.Same(t, near, pick(), "the slower proxy of the same name in another provider is not the pick")
}

func TestURLTestPicksAfreshWhenARefreshLeavesItsNameAmbiguous(t *testing.T) {
	old := &measuredURLTestProxy{Proxy: namedProxy("hk"), delay: 100}
	other := &measuredURLTestProxy{Proxy: namedProxy("hk"), delay: 120}
	a := &refreshableProvider{fakeProvider: fakeProvider{name: "a", proxies: []C.Proxy{old}}, version: 1}
	pick := sameNamedURLTest(t, a,
		&refreshableProvider{fakeProvider: fakeProvider{name: "b", proxies: []C.Proxy{other}}, version: 1},
	)
	require.Same(t, old, pick())

	renewed := &measuredURLTestProxy{Proxy: namedProxy("hk"), delay: 95}
	a.proxies, a.version = []C.Proxy{renewed}, 2
	require.Same(t, renewed, pick(), "two proxies now carry the name, so the fastest wins")
}

func TestURLTestLeavesAnUnmeasuredPickOnceAMemberIsMeasured(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	first, measured := namedProxy("first"), namedProxy("measured")
	group, err := NewURLTest(
		GroupCommonOption{Name: "auto", URL: server.URL},
		URLTestOption{},
		namedProxy("COMPATIBLE"),
		[]P.ProxyProvider{&fakeProvider{name: "p", proxies: []C.Proxy{first, measured}}},
	)
	require.NoError(t, err)
	require.Equal(t, "first", group.Now())

	_, err = measured.URLTest(context.Background(), server.URL, nil)
	require.NoError(t, err)

	require.Equal(t, "first", group.Now())

	time.Sleep(unmeasuredPickHold)
	require.Equal(t, "measured", group.Now())
}
