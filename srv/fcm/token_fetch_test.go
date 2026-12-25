package fcm

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/uniqush/uniqush-push/push"
)

// pushWithTokenEndpoint pushes once with a real authenticated client whose
// access tokens come from tokenURI. The fetch has to fail, or the push goes
// on to FCM.
func pushWithTokenEndpoint(t *testing.T, tokenURI string) *push.Result {
	t.Helper()
	var account map[string]string
	if err := json.Unmarshal(serviceAccountJSON(t), &account); err != nil {
		t.Fatal(err)
	}
	account["token_uri"] = tokenURI
	body, err := json.Marshal(account)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "service-account.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}

	service := NewPushService("fcm").(*pushService)
	defer service.Finalize()
	psp := newTestPSP(t, service)
	psp.VolatileData["credentialsfile"] = path
	return pushOnce(t, service, psp, newTestDP(t, service, "token"), &push.Notification{Data: map[string]string{"msg": "x"}})
}

func TestTokenEndpointServerErrorIsRetried(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "25")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	result := pushWithTokenEndpoint(t, server.URL)

	retry, ok := result.Err.(*push.RetryError)
	if !ok {
		t.Fatalf("result error = %T %v, want *push.RetryError", result.Err, result.Err)
	}
	if retry.After != 25*time.Second {
		t.Errorf("retry after %v, want the 25s the token endpoint asked for", retry.After)
	}
}

func TestTokenEndpointRateLimitIsRetried(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	result := pushWithTokenEndpoint(t, server.URL)

	retry, ok := result.Err.(*push.RetryError)
	if !ok {
		t.Fatalf("result error = %T %v, want *push.RetryError", result.Err, result.Err)
	}
	if retry.After != defaultQuotaRetry {
		t.Errorf("retry after %v, want %v as for a 429 from FCM", retry.After, defaultQuotaRetry)
	}
}

func TestRefusedCredentialsAreNotRetried(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
	}))
	defer server.Close()

	result := pushWithTokenEndpoint(t, server.URL)

	var refused *oauth2.RetrieveError
	connectionErr, ok := result.Err.(*push.ConnectionError)
	if !ok || !errors.As(connectionErr.Err, &refused) {
		t.Fatalf("result error = %T %v, want a ConnectionError with the token endpoint's answer", result.Err, result.Err)
	}
}

// The backend decides from the cause whether to retry a ConnectionError.
func TestTokenConnectionFailureKeepsItsCause(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()

	result := pushWithTokenEndpoint(t, "http://"+address)

	var opErr *net.OpError
	connectionErr, ok := result.Err.(*push.ConnectionError)
	if !ok || !errors.As(connectionErr.Err, &opErr) {
		t.Fatalf("result error = %T %v, want a ConnectionError that unwraps to a *net.OpError", result.Err, result.Err)
	}
}

func TestStalledTokenFetchTimesOut(t *testing.T) {
	original := tokenFetchTimeout
	tokenFetchTimeout = 100 * time.Millisecond
	defer func() { tokenFetchTimeout = original }()

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)

	results := make(chan *push.Result, 1)
	go func() { results <- pushWithTokenEndpoint(t, server.URL) }()
	select {
	case result := <-results:
		var timeout net.Error
		connectionErr, ok := result.Err.(*push.ConnectionError)
		if !ok || !errors.As(connectionErr.Err, &timeout) || !timeout.Timeout() {
			t.Fatalf("result error = %T %v, want a ConnectionError that is a timeout", result.Err, result.Err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the push is still waiting for a stalled token endpoint")
	}
}
