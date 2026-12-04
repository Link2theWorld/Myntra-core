package outbound

import "sync"

// ExternalParser builds a proxy type implemented outside this module, so an
// embedding program can add a protocol without patching ParseProxy.
type ExternalParser func(mapping map[string]any, basic BasicOption) (ProxyAdapter, error)

var externalParsers sync.Map

func RegisterExternal(proxyType string, parse ExternalParser) {
	externalParsers.Store(proxyType, parse)
}

func LookupExternal(proxyType string) (ExternalParser, bool) {
	parse, ok := externalParsers.Load(proxyType)
	if !ok {
		return nil, false
	}
	return parse.(ExternalParser), true
}
