package dns

import (
	"context"
	"testing"

	"github.com/metacubex/http"
	"github.com/stretchr/testify/require"
)

type dohRedirectTransport func(*http.Request) (*http.Response, error)

func (f dohRedirectTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestDoHRedirectReferer(t *testing.T) {
	const endpoint = "https://resolver.test:443/dns-query?profile=example"
	for _, tc := range []struct {
		name, location, referer string
	}{
		{name: "same origin", location: "/new-query", referer: endpoint},
		{name: "implicit default port", location: "https://resolver.test/new-query", referer: endpoint},
		{name: "different host casing", location: "https://Resolver.test:443/new-query", referer: endpoint},
		{name: "different host", location: "https://other.test/new-query"},
		{name: "different port", location: "https://resolver.test:8443/new-query"},
		{name: "different scheme", location: "http://resolver.test/new-query"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doh := newDoHClient(endpoint, nil, false, nil, nil, "").(*dnsOverHTTPS)
			t.Cleanup(func() { _ = doh.Close() })
			client, err := doh.createClient(context.Background())
			require.NoError(t, err)

			var requests int
			client.Transport = dohRedirectTransport(func(req *http.Request) (*http.Response, error) {
				requests++
				if requests == 1 {
					return &http.Response{
						StatusCode: http.StatusFound,
						Header:     http.Header{"Location": {tc.location}},
						Body:       http.NoBody,
					}, nil
				}
				if tc.referer == "" {
					require.Empty(t, req.Header.Values("Referer"))
				} else {
					require.Equal(t, tc.referer, req.Referer())
				}
				return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
			})

			resp, err := client.Get(endpoint)
			require.NoError(t, err)
			defer resp.Body.Close()
			require.Equal(t, http.StatusOK, resp.StatusCode)
			require.Equal(t, 2, requests)
		})
	}
}
