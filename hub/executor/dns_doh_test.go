package executor

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/dns"

	D "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

func TestConfiguredDoHEndpointKeepsQuery(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		params := r.URL.Query()
		if r.URL.Path != "/dns-query" {
			http.NotFound(w, r)
			return
		}
		request, err := base64.RawURLEncoding.DecodeString(params.Get("dns"))
		var msg D.Msg
		if err != nil || msg.Unpack(request) != nil {
			http.Error(w, "invalid DNS message", http.StatusBadRequest)
			return
		}
		reply := new(D.Msg).SetReply(&msg)
		if params.Get("profile") == "family" {
			reply.Rcode = D.RcodeNameError
		}
		response, err := reply.Pack()
		if err != nil {
			http.Error(w, "invalid DNS reply", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(response)
	}))
	defer upstream.Close()

	for _, tc := range []struct {
		name, query string
		wantRcode   int
	}{
		{name: "default", wantRcode: D.RcodeSuccess},
		{name: "family", query: "?profile=family", wantRcode: D.RcodeNameError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.Parse([]byte(fmt.Sprintf(`
dns:
  enable: true
  nameserver:
    - '%s/dns-query%s#skip-cert-verify=true'
`, upstream.URL, tc.query)))
			require.NoError(t, err)
			resolvers := dns.NewResolver(dns.Config{Main: cfg.DNS.NameServer, Default: cfg.DNS.DefaultNameserver})
			t.Cleanup(resolvers.ResetConnection)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			query := new(D.Msg).SetQuestion("example.test.", D.TypeA)
			reply, err := resolvers.ExchangeContext(ctx, query)
			require.NoError(t, err)
			require.Equal(t, tc.wantRcode, reply.Rcode)
		})
	}
}
