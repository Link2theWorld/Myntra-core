package fakeip

import (
	"errors"
	"net/netip"
	"strings"
	"sync"

	"github.com/metacubex/mihomo/component/profile/cachefile"

	"go4.org/netipx"
)

const (
	offsetKey       = "key-offset-fake-ip"
	cycleKey        = "key-cycle-fake-ip"
	skipOccupiedKey = "key-skip-occupied-fake-ip"
)

type store interface {
	GetByHost(host string) (netip.Addr, bool)
	PutByHost(host string, ip netip.Addr)
	GetByIP(ip netip.Addr) (string, bool)
	PutByIP(ip netip.Addr, host string)
	DelByIP(ip netip.Addr)
	Exist(ip netip.Addr) bool
	CloneTo(store)
	FlushFakeIP() error
}

// Pool is an implementation about fake ip generator without storage
type Pool struct {
	gateway      netip.Addr
	first        netip.Addr
	last         netip.Addr
	offset       netip.Addr
	cycle        bool
	skipOccupied bool
	mux          sync.Mutex
	ipnet        netip.Prefix
	store        store
}

// Lookup return a fake ip with host
func (p *Pool) Lookup(host string) netip.Addr {
	p.mux.Lock()
	defer p.mux.Unlock()

	// RFC4343: DNS Case Insensitive, we SHOULD return result with all cases.
	host = strings.ToLower(host)
	// A persistent store is shared by every pool, so it can still hold an address
	// from a range used before; that one is no longer a fake IP here.
	if ip, exist := p.store.GetByHost(host); exist && p.allocates(ip) {
		return ip
	}

	ip := p.get(host)
	p.store.PutByHost(host, ip)
	return ip
}

// LookBack return host with the fake ip
func (p *Pool) LookBack(ip netip.Addr) (string, bool) {
	p.mux.Lock()
	defer p.mux.Unlock()

	return p.store.GetByIP(ip)
}

// Exist returns if given ip exists in fake-ip pool
func (p *Pool) Exist(ip netip.Addr) bool {
	p.mux.Lock()
	defer p.mux.Unlock()

	return p.store.Exist(ip)
}

// Gateway return gateway ip
func (p *Pool) Gateway() netip.Addr {
	return p.gateway
}

// Broadcast return the last ip
func (p *Pool) Broadcast() netip.Addr {
	return p.last
}

// IPNet return raw ipnet
func (p *Pool) IPNet() netip.Prefix {
	return p.ipnet
}

// allocates reports whether ip is one this pool hands out.
func (p *Pool) allocates(ip netip.Addr) bool {
	return !ip.Less(p.first) && ip.Less(p.last)
}

// CloneFrom clone cache from old pool
func (p *Pool) CloneFrom(o *Pool) {
	// the old entries are only still fake IPs if the new range covers all of them
	if o.first.Less(p.first) || p.last.Less(o.last) {
		return
	}

	p.mux.Lock()
	defer p.mux.Unlock()

	o.mux.Lock()
	defer o.mux.Unlock()

	o.store.CloneTo(p.store)

	// the allocation state only matches the cloned entries if both pools cover the same range
	if o.first == p.first && o.last == p.last {
		p.offset, p.cycle = o.offset, o.cycle
		p.skipOccupied = o.skipOccupied
	} else {
		p.skipOccupied = true
	}
}

func (p *Pool) advance() {
	p.offset = p.offset.Next()

	if p.offset.Less(p.first) {
		p.offset = p.first
	} else if !p.offset.Less(p.last) {
		p.cycle = true
		p.offset = p.first
	}
}

func (p *Pool) get(host string) netip.Addr {
	p.advance()

	if p.skipOccupied {
		start := p.offset
		for p.store.Exist(p.offset) {
			p.advance()
			if p.offset == start {
				p.skipOccupied = false
				break
			}
		}
	}

	if p.cycle || p.store.Exist(p.offset) {
		p.store.DelByIP(p.offset)
	}

	p.store.PutByIP(p.offset, host)
	return p.offset
}

func (p *Pool) FlushFakeIP() error {
	err := p.store.FlushFakeIP()
	if err == nil {
		p.cycle = false
		p.skipOccupied = false
		p.offset = p.first.Prev()
	}
	return err
}

func (p *Pool) StoreState() {
	if s, ok := p.store.(*cachefileStore); ok {
		p.mux.Lock()
		defer p.mux.Unlock()

		s.PutByHost(offsetKey, p.offset)
		if p.cycle {
			s.PutByHost(cycleKey, p.offset)
		}
		marker := netip.IPv4Unspecified()
		if p.skipOccupied {
			marker = p.first
		}
		s.PutByHost(skipOccupiedKey, marker)
	}
}

func (p *Pool) restoreState() {
	if s, ok := p.store.(*cachefileStore); ok {
		if _, exist := s.GetByHost(cycleKey); exist {
			p.cycle = true
		}

		if offset, exist := s.GetByHost(offsetKey); exist {
			if p.ipnet.Contains(offset) {
				// a reserved address of this range (left by another range) is no usable cursor,
				// so keep the default one; the entries kept in the store still need skipping
				if p.allocates(offset) {
					p.offset = offset
				}
				if marker, exist := s.GetByHost(skipOccupiedKey); exist {
					p.skipOccupied = !marker.IsUnspecified()
				}
				// the range may have grown while stopped, and a pool that wrapped would
				// then reuse addresses still mapped before it reaches the new free ones
				if p.cycle {
					p.skipOccupied = true
				}
			} else {
				_ = p.FlushFakeIP()
			}
		} else if s.Exist(p.first) {
			_ = p.FlushFakeIP()
		}
	}
}

type Options struct {
	IPNet netip.Prefix

	// Size sets the maximum number of entries in memory
	// and does not work if Persistence is true
	Size int

	// Persistence will save the data to disk.
	// Size will not work and record will be fully stored.
	Persistence bool
}

// New return Pool instance
func New(options Options) (*Pool, error) {
	var (
		hostAddr = options.IPNet.Masked().Addr()
		gateway  = hostAddr.Next()
		first    = gateway.Next().Next().Next() // default start with 198.18.0.4
		last     = netipx.PrefixLastIP(options.IPNet)
	)

	if !options.IPNet.IsValid() || !first.IsValid() || !first.Less(last) {
		return nil, errors.New("ipnet don't have valid ip")
	}

	pool := &Pool{
		gateway: gateway,
		first:   first,
		last:    last,
		offset:  first.Prev(),
		cycle:   false,
		ipnet:   options.IPNet,
	}
	if options.Persistence {
		pool.store = newCachefileStore(cachefile.Cache(), options.IPNet)
	} else {
		pool.store = newMemoryStore(options.Size)
	}

	pool.restoreState()

	return pool, nil
}
