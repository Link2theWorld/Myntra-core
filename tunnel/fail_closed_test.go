package tunnel

import (
	"testing"

	C "github.com/metacubex/mihomo/constant"
)

type stubProxy struct {
	C.Proxy
	name string
	tp   C.AdapterType
	udp  bool
}

func (p stubProxy) Name() string                     { return p.name }
func (p stubProxy) Type() C.AdapterType              { return p.tp }
func (p stubProxy) SupportUDP() bool                 { return p.udp }
func (p stubProxy) Unwrap(*C.Metadata, bool) C.Proxy { return nil }

type stubRule struct {
	C.Rule
	target string
}

func (r stubRule) Match(*C.Metadata, C.RuleMatchHelper) (bool, string) { return true, r.target }

func useStubTunnel(t *testing.T, rulesUsed []C.Rule) {
	t.Helper()
	configMux.Lock()
	oldProxies, oldRules, oldSub := proxies, rules, subRules
	proxies = map[string]C.Proxy{
		"DIRECT": stubProxy{name: "DIRECT", tp: C.Direct, udp: true},
		"REJECT": stubProxy{name: "REJECT", tp: C.Reject, udp: true},
		"NODE":   stubProxy{name: "NODE", tp: C.Http},
	}
	rules, subRules = rulesUsed, nil
	configMux.Unlock()
	t.Cleanup(func() {
		configMux.Lock()
		proxies, rules, subRules = oldProxies, oldRules, oldSub
		configMux.Unlock()
		FailClosed.Store(false)
	})
}

func TestFailClosedRejectsAFlowNoRuleMatches(t *testing.T) {
	useStubTunnel(t, nil)
	metadata := &C.Metadata{NetWork: C.TCP, DstPort: 443}

	if proxy, _, _ := match(metadata, C.RuleMatchHelper{}); proxy.Name() != "DIRECT" {
		t.Fatalf("open tunnel sent the flow to %s, want mihomo's DIRECT", proxy.Name())
	}
	FailClosed.Store(true)
	if proxy, _, _ := match(metadata, C.RuleMatchHelper{}); proxy.Name() != "REJECT" {
		t.Errorf("fail-closed tunnel sent the flow to %s, want REJECT", proxy.Name())
	}
}

func TestFailClosedRejectsUDPTheMatchedProxyCannotCarry(t *testing.T) {
	useStubTunnel(t, []C.Rule{stubRule{target: "NODE"}, stubRule{target: "DIRECT"}})
	FailClosed.Store(true)

	proxy, _, err := match(&C.Metadata{NetWork: C.UDP, DstPort: 3478}, C.RuleMatchHelper{})

	if err != nil || proxy.Name() != "REJECT" {
		t.Errorf("UDP went to %v (%v), want REJECT instead of the next rule's DIRECT", proxy, err)
	}
}

func TestFailClosedReportsAMissingReject(t *testing.T) {
	useStubTunnel(t, nil)
	configMux.Lock()
	delete(proxies, "REJECT")
	configMux.Unlock()
	FailClosed.Store(true)

	if proxy, _, err := match(&C.Metadata{NetWork: C.TCP}, C.RuleMatchHelper{}); proxy != nil || err == nil {
		t.Errorf("match = %v, %v, want an error rather than a nil proxy", proxy, err)
	}
}
