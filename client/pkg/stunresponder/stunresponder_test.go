package stunresponder

import (
	"net"
	"testing"
	"time"

	"github.com/pion/stun/v2"
)

// startTestResponder binds an ephemeral UDP4 port on loopback and serves in
// the background. Returns the responder and its address.
func startTestResponder(t *testing.T, otherAddr string) *Responder {
	t.Helper()
	r, err := New("127.0.0.1:0", otherAddr, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	go func() { _ = r.Serve() }()
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func roundTrip(t *testing.T, r *Responder) *stun.Message {
	t.Helper()
	conn, err := net.DialUDP("udp4", nil, r.Addr().(*net.UDPAddr))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	req, err := stun.Build(stun.TransactionID, stun.BindingRequest)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if _, err := conn.Write(req.Raw); err != nil {
		t.Fatalf("write: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1500)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	res := new(stun.Message)
	res.Raw = buf[:n]
	if err := res.Decode(); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if res.Type != stun.BindingSuccess {
		t.Fatalf("type = %s, want BindingSuccess", res.Type)
	}
	if res.TransactionID != req.TransactionID {
		t.Fatal("transaction id mismatch")
	}
	return res
}

func TestBindingWithOtherAddress(t *testing.T) {
	r := startTestResponder(t, "203.0.113.9:3478")
	res := roundTrip(t, r)

	var xor stun.XORMappedAddress
	if err := xor.GetFrom(res); err != nil {
		t.Fatalf("XOR-MAPPED-ADDRESS missing: %v", err)
	}
	if !xor.IP.Equal(net.ParseIP("127.0.0.1")) {
		t.Fatalf("xor ip = %s, want 127.0.0.1", xor.IP)
	}
	if xor.Port <= 0 || xor.Port > 65535 {
		t.Fatalf("xor port = %d out of range", xor.Port)
	}

	var other stun.OtherAddress
	if err := other.GetFrom(res); err != nil {
		t.Fatalf("OTHER-ADDRESS missing: %v", err)
	}
	if !other.IP.Equal(net.ParseIP("203.0.113.9")) || other.Port != 3478 {
		t.Fatalf("other = %s:%d, want 203.0.113.9:3478", other.IP, other.Port)
	}
}

func TestBindingWithoutPeer(t *testing.T) {
	r := startTestResponder(t, "")
	res := roundTrip(t, r)

	var xor stun.XORMappedAddress
	if err := xor.GetFrom(res); err != nil {
		t.Fatalf("XOR-MAPPED-ADDRESS missing: %v", err)
	}
	var other stun.OtherAddress
	if err := other.GetFrom(res); err == nil {
		t.Fatal("OTHER-ADDRESS must be absent when peer is empty")
	}
}

func TestIgnoresGarbageAndNonBinding(t *testing.T) {
	r := startTestResponder(t, "203.0.113.9:3478")
	conn, err := net.DialUDP("udp4", nil, r.Addr().(*net.UDPAddr))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	buf := make([]byte, 1500)

	// Garbage bytes: no response.
	if _, err := conn.Write([]byte("not a stun message")); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Read(buf); err == nil {
		t.Fatal("garbage datagram got a response")
	}

	// Binding indication (not a request): no response.
	ind, err := stun.Build(stun.TransactionID, stun.NewType(stun.MethodBinding, stun.ClassIndication))
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, err := conn.Write(ind.Raw); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Read(buf); err == nil {
		t.Fatal("binding indication got a response")
	}
}

func TestRateLimit(t *testing.T) {
	r := startTestResponder(t, "")
	// Drain the burst directly against the bucket for the loopback IP.
	for i := 0; i < int(rateBurst); i++ {
		if !r.allow("198.51.100.7") {
			t.Fatalf("request %d within burst was denied", i)
		}
	}
	if r.allow("198.51.100.7") {
		t.Fatal("request beyond burst was allowed")
	}
	// A different source IP has its own bucket.
	if !r.allow("198.51.100.8") {
		t.Fatal("different source IP was denied")
	}
}

func TestNewRejectsIPv6Peer(t *testing.T) {
	if _, err := New("127.0.0.1:0", "[2001:db8::1]:3478", nil); err == nil {
		t.Fatal("IPv6 peer accepted, want error")
	}
}
