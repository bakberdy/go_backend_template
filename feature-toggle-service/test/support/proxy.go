package support

import (
	"io"
	"net"
	"sync"
	"testing"
)

// Proxy passes connections on to a server. A test can cut it off, which looks
// like a server that has stopped.
type Proxy struct {
	Address string // host and port

	target      string
	mu          sync.Mutex
	cut         bool
	connections map[net.Conn]bool
}

// StartProxy starts a proxy for the server at target, a host and a port.
func StartProxy(t *testing.T, target string) *Proxy {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &Proxy{Address: listener.Addr().String(), target: target, connections: map[net.Conn]bool{}}
	t.Cleanup(func() {
		listener.Close()
		p.Cut(true)
	})
	go func() {
		for {
			from, err := listener.Accept()
			if err != nil {
				return
			}
			go p.pass(from)
		}
	}()
	return p
}

// Cut ends every connection and refuses new ones, or accepts them again.
func (p *Proxy) Cut(cut bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cut = cut
	if cut {
		for connection := range p.connections {
			connection.Close()
		}
	}
}

func (p *Proxy) pass(from net.Conn) {
	defer from.Close()
	to, err := net.Dial("tcp", p.target)
	if err != nil {
		return
	}
	defer to.Close()
	if !p.keep(from, to) {
		return
	}
	defer p.forget(from, to)
	done := make(chan struct{}, 2)
	send := func(to, from net.Conn) {
		_, _ = io.Copy(to, from)
		done <- struct{}{}
	}
	go send(to, from)
	go send(from, to)
	<-done
}

func (p *Proxy) keep(connections ...net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, connection := range connections {
		p.connections[connection] = true
	}
	return !p.cut
}

func (p *Proxy) forget(connections ...net.Conn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, connection := range connections {
		delete(p.connections, connection)
	}
}
