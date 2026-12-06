package executor

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/config"

	D "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

func TestDNSReloadKeepsMappingIndependentOfOldLookup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	defer conn.Close()
	started, release := make(chan struct{}, 1), make(chan struct{})
	ip := netip.MustParseAddr("192.0.2.10")
	upstream := &D.Server{PacketConn: conn, Handler: D.HandlerFunc(func(w D.ResponseWriter, q *D.Msg) {
		name := q.Question[0].Name
		if name == "pending.example." {
			select {
			case started <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-ctx.Done():
				return
			}
		}
		r := new(D.Msg).SetReply(q)
		r.Answer = []D.RR{&D.A{
			Hdr: D.RR_Header{Name: name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 30},
			A:   ip.AsSlice(),
		}}
		_ = w.WriteMsg(r)
	})}
	go func() { _ = upstream.ActivateAndServe() }()
	defer func() {
		cancel()
		shutdown, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		_ = upstream.ShutdownContext(shutdown)
	}()

	cfg, err := config.Parse([]byte(fmt.Sprintf(
		"dns:\n  enable: true\n  enhanced-mode: redir-host\n  nameserver: [\"%s\"]\n",
		conn.LocalAddr(),
	)))
	require.NoError(t, err)
	updateDNS(cfg.DNS, false)
	t.Cleanup(func() { updateDNS(&config.DNS{}, false) })
	oldService, oldMapper := resolver.DefaultService, resolver.DefaultHostMapper
	query := func(service resolver.Service, name string) error {
		_, err := service.ServeMsg(ctx, new(D.Msg).SetQuestion(name+".", D.TypeA))
		return err
	}
	checkHost := func(mapper resolver.Enhancer, want string) {
		t.Helper()
		host, found := mapper.FindHostByIP(ip)
		require.True(t, found)
		require.Equal(t, want, host)
	}
	require.NoError(t, query(oldService, "retained.example"))
	checkHost(oldMapper, "retained.example")

	finished := make(chan error, 1)
	go func() { finished <- query(oldService, "pending.example") }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("old DNS query did not reach upstream")
	}

	updateDNS(cfg.DNS, false)
	newMapper := resolver.DefaultHostMapper
	checkHost(newMapper, "retained.example")
	close(release)
	select {
	case err := <-finished:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("old DNS query did not finish")
	}

	checkHost(oldMapper, "pending.example")
	checkHost(newMapper, "retained.example")
	require.NoError(t, query(resolver.DefaultService, "current.example"))
	checkHost(newMapper, "current.example")
}
