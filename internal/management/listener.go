package management

import (
	"net"
	"sync"

	"github.com/WhitenWhiten/topophany/internal/secure"
)

// Unauthenticated sockets use a peer slot. After authentication they use an
// installation or operator slot. Both use a global socket slot until closed.
type connectionBudget struct {
	net.Listener
	slots         chan struct{}
	perPeer       int
	mu            sync.Mutex
	peers         map[string]int
	principals    map[string]int
	authenticated int
}

func (l *connectionBudget) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		peer := secure.PeerScope(conn.RemoteAddr())
		if l.reserve(peer) {
			return &budgetConnection{Conn: conn, budget: l, peer: peer}, nil
		}
		_ = conn.Close()
	}
}

func (l *connectionBudget) reserve(peer string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.perPeer > 0 && l.peers[peer] >= l.perPeer {
		return false
	}
	select {
	case l.slots <- struct{}{}:
		if l.peers == nil {
			l.peers = map[string]int{}
		}
		l.peers[peer]++
		return true
	default:
		return false
	}
}

type budgetConnection struct {
	net.Conn
	once      sync.Once
	budget    *connectionBudget
	peer      string
	principal string // principal and closed are protected by budget.mu
	closed    bool
}

func (c *budgetConnection) authenticate(principal string) bool {
	l := c.budget
	l.mu.Lock()
	defer l.mu.Unlock()
	if c.closed {
		return false
	}
	if c.principal != "" {
		return c.principal == principal
	}
	maximum := cap(l.slots)
	if l.authenticated >= max(1, maximum-maximum/4) || l.principals[principal] >= max(1, min(8, maximum/4)) {
		return false
	}
	releaseConnectionSlot(l.peers, c.peer)
	if l.principals == nil {
		l.principals = map[string]int{}
	}
	c.principal = principal
	l.principals[principal]++
	l.authenticated++
	return true
}

func (c *budgetConnection) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		l := c.budget
		l.mu.Lock()
		defer l.mu.Unlock()
		c.closed = true
		if c.principal == "" {
			releaseConnectionSlot(l.peers, c.peer)
		} else {
			releaseConnectionSlot(l.principals, c.principal)
			l.authenticated--
		}
		<-l.slots
	})
	return err
}

func releaseConnectionSlot(counts map[string]int, id string) {
	if counts[id]--; counts[id] == 0 {
		delete(counts, id)
	}
}
