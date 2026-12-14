package webpush

import (
	"errors"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/uniqush/uniqush-push/push"
)

// A subscription endpoint is a capability: whoever holds it can push to that
// browser. net/http quotes the request URL in its errors, and uniqush logs
// those errors and returns them from /push.
const secretToken = "SECRETTOKEN123"

type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func TestConnectionErrorsDoNotQuoteTheEndpoint(t *testing.T) {
	testCases := []struct {
		name      string
		transport error
		wantCause string
		wantIs    error
		timeout   bool
	}{
		{
			name:      "refused",
			transport: &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)},
			wantCause: "connection refused",
			wantIs:    syscall.ECONNREFUSED,
		},
		{
			name:      "dns failure",
			transport: &net.OpError{Op: "dial", Net: "tcp", Err: &net.DNSError{Err: "no such host", Name: "push.invalid", IsNotFound: true}},
			wantCause: "no such host",
		},
		{
			name:      "timeout",
			transport: &net.OpError{Op: "dial", Net: "tcp", Err: timeoutError{}},
			wantCause: "i/o timeout",
			timeout:   true,
		},
		{
			name:      "tls",
			transport: errors.New("tls: handshake failure"),
			wantCause: "handshake failure",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			service := newTestService(t, func(*http.Request) (*http.Response, error) { return nil, tc.transport })
			defer service.Finalize()
			psp := newTestPSP(t, service)
			dp := newTestDP(t, service)
			dp.FixedData["endpoint"] = "https://10.0.0.1/send/" + secretToken

			result := pushOnce(t, service, psp, dp, &push.Notification{Data: map[string]string{"msg": "hi"}})
			connErr, ok := result.Err.(*push.ConnectionError)
			if !ok {
				t.Fatalf("Expected a ConnectionError, got %T: %v", result.Err, result.Err)
			}
			text := connErr.Error()
			if !strings.Contains(text, tc.wantCause) {
				t.Errorf("The cause %q is missing from %q", tc.wantCause, text)
			}
			if !strings.Contains(text, "Post") {
				t.Errorf("The HTTP method is missing from %q", text)
			}
			for _, leaked := range []string{secretToken, "10.0.0.1/send"} {
				if strings.Contains(text, leaked) {
					t.Errorf("%q leaks %q", text, leaked)
				}
			}
			if tc.wantIs != nil && !errors.Is(connErr.Err, tc.wantIs) {
				t.Errorf("errors.Is(%v) lost: %v", tc.wantIs, connErr.Err)
			}
			var netErr interface{ Timeout() bool }
			if got := errors.As(connErr.Err, &netErr) && netErr.Timeout(); got != tc.timeout {
				t.Errorf("Timeout() = %v, want %v", got, tc.timeout)
			}
			var opErr *net.OpError
			if !errors.As(connErr.Err, &opErr) && tc.name != "tls" {
				t.Errorf("The *net.OpError is no longer reachable: %v", connErr.Err)
			}
		})
	}
}

func TestRefusedLocalPortDoesNotQuoteTheEndpoint(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()

	service := NewPushService("webpush").(*pushService)
	defer service.Finalize()
	allowPrivate(service, true)
	psp := newTestPSP(t, service)
	dp := newTestDP(t, service)
	dp.FixedData["endpoint"] = "http://" + addr + "/send/" + secretToken

	result := pushOnce(t, service, psp, dp, &push.Notification{Data: map[string]string{"msg": "hi"}})
	connErr, ok := result.Err.(*push.ConnectionError)
	if !ok {
		t.Fatalf("Expected a ConnectionError, got %T: %v", result.Err, result.Err)
	}
	refused := syscall.ECONNREFUSED
	if runtime.GOOS == "windows" {
		refused = syscall.Errno(10061)
	}
	if !errors.Is(connErr.Err, refused) {
		t.Fatalf("The connection refusal is no longer reachable: %v", connErr.Err)
	}
	if !strings.Contains(connErr.Error(), connErr.Err.Error()) {
		t.Errorf("The cause is missing from %q", connErr)
	}
	if strings.Contains(connErr.Error(), secretToken) {
		t.Errorf("%q leaks the endpoint", connErr)
	}
}

func TestMalformedEndpointErrorsDoNotQuoteTheEndpoint(t *testing.T) {
	service := newTestService(t, nil)
	defer service.Finalize()
	for _, endpoint := range []string{
		"https://example.org/" + secretToken + "\x7f",
		"https://exa mple.org/" + secretToken,
		"https://example.org:badport/" + secretToken,
	} {
		for name, err := range map[string]error{
			"syntax": service.endpointPolicy().ValidateSyntax(endpoint),
			"send":   service.endpointPolicy().ValidateForSend(endpoint),
		} {
			if err == nil {
				t.Errorf("%s: %q was accepted", name, endpoint)
				continue
			}
			if strings.Contains(err.Error(), secretToken) {
				t.Errorf("%s: %q leaks the endpoint", name, err)
			}
		}
	}
}
