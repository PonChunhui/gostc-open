// Package stunresponder implements a minimal STUN (RFC 5389) Binding
// responder with RFC 5780 OTHER-ADDRESS support.
//
// It exists to serve frp's nathole.Discover, which requires a STUN server
// that advertises OTHER-ADDRESS pointing at a *different* public IP and
// answers a second Binding request sent to that address. Two deployments of
// this responder on two different public IPs, pointing at each other via
// the -stun-peer flag, form such a "dual-IP STUN" pair.
//
// Only Binding requests are answered. No allocation, no authentication,
// no TCP/TLS: the response is a few dozen bytes, and each source IP is
// rate limited.
package stunresponder

import (
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/pion/stun/v2"
)

// LogFunc receives printf-style log messages. nil disables logging.
type LogFunc func(format string, args ...any)

const (
	maxDatagramSize = 1500

	// Per-source-IP token bucket: 10 requests/second, burst 20.
	rateRefillPerSec = 10.0
	rateBurst        = 20.0
	rateIdleTTL      = 10 * time.Minute
	rateSweepEvery   = 5 * time.Minute
	rateMaxEntries   = 8192
)

// Responder is a UDP STUN Binding responder.
type Responder struct {
	conn  *net.UDPConn
	other *net.UDPAddr // advertised as OTHER-ADDRESS; nil = omit attribute
	log   LogFunc

	mu      sync.Mutex
	buckets map[string]*bucket
	sweptAt time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// New binds a UDP4 socket on listenAddr (e.g. ":3478") and prepares the
// responder. otherAddr (e.g. "203.0.113.9:3478"), when non-empty, must be a
// UDP4 address of the peer responder on a different public IP; it is
// advertised to clients as OTHER-ADDRESS.
func New(listenAddr, otherAddr string, log LogFunc) (*Responder, error) {
	laddr, err := net.ResolveUDPAddr("udp4", listenAddr)
	if err != nil {
		return nil, fmt.Errorf("stun listen addr: %w", err)
	}
	var other *net.UDPAddr
	if otherAddr != "" {
		other, err = net.ResolveUDPAddr("udp4", otherAddr)
		if err != nil {
			return nil, fmt.Errorf("stun peer addr: %w", err)
		}
		if other.IP.To4() == nil {
			return nil, fmt.Errorf("stun peer addr must be IPv4: %s", otherAddr)
		}
	}
	conn, err := net.ListenUDP("udp4", laddr)
	if err != nil {
		return nil, fmt.Errorf("stun listen udp: %w", err)
	}
	if log == nil {
		log = func(string, ...any) {}
	}
	return &Responder{
		conn:    conn,
		other:   other,
		log:     log,
		buckets: make(map[string]*bucket),
		sweptAt: time.Now(),
	}, nil
}

// Addr returns the bound local address (useful when listening on port 0).
func (r *Responder) Addr() net.Addr { return r.conn.LocalAddr() }

// Close stops the responder.
func (r *Responder) Close() error { return r.conn.Close() }

// Serve runs the read/answer loop until the socket is closed.
func (r *Responder) Serve() error {
	buf := make([]byte, maxDatagramSize)
	for {
		n, src, err := r.conn.ReadFromUDP(buf)
		if err != nil {
			return err
		}
		resp, err := r.handle(buf[:n], src)
		if err != nil || resp == nil {
			continue
		}
		if _, err := r.conn.WriteToUDP(resp, src); err != nil {
			r.log("stun write to %s error: %v", src, err)
		}
	}
}

// handle validates one datagram and builds the Binding response.
// Returns (nil, nil) for datagrams that must be silently ignored.
func (r *Responder) handle(data []byte, src *net.UDPAddr) ([]byte, error) {
	if !stun.IsMessage(data) {
		return nil, nil
	}
	req := new(stun.Message)
	req.Raw = append([]byte(nil), data...)
	if err := req.Decode(); err != nil {
		return nil, nil
	}
	if req.Type != stun.BindingRequest {
		return nil, nil
	}
	if !r.allow(src.IP.String()) {
		return nil, nil
	}

	setters := []stun.Setter{
		stun.NewTransactionIDSetter(req.TransactionID),
		stun.BindingSuccess,
		&stun.XORMappedAddress{IP: src.IP, Port: src.Port},
	}
	if r.other != nil {
		setters = append(setters, &stun.OtherAddress{IP: r.other.IP, Port: r.other.Port})
	}
	res := new(stun.Message)
	if err := res.Build(setters...); err != nil {
		return nil, err
	}
	return res.Raw, nil
}

// allow implements the per-source-IP token bucket.
func (r *Responder) allow(ip string) bool {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()

	if now.Sub(r.sweptAt) > rateSweepEvery || len(r.buckets) > rateMaxEntries {
		for k, b := range r.buckets {
			if now.Sub(b.last) > rateIdleTTL {
				delete(r.buckets, k)
			}
		}
		if len(r.buckets) > rateMaxEntries {
			r.buckets = make(map[string]*bucket)
		}
		r.sweptAt = now
	}

	b, ok := r.buckets[ip]
	if !ok {
		b = &bucket{tokens: rateBurst, last: now}
		r.buckets[ip] = b
	}
	b.tokens += now.Sub(b.last).Seconds() * rateRefillPerSec
	if b.tokens > rateBurst {
		b.tokens = rateBurst
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// Listen is the convenience entrypoint: bind and serve until failure.
func Listen(listenAddr, otherAddr string, log LogFunc) error {
	r, err := New(listenAddr, otherAddr, log)
	if err != nil {
		return err
	}
	defer r.Close()
	if log != nil {
		log("stun responder listening on %s (other-address %q)", r.Addr(), otherAddr)
	}
	return r.Serve()
}
