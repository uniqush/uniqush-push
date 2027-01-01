package fcm

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/oauth2"

	"github.com/uniqush/uniqush-push/push"
)

// pushWithTokenEndpoint pushes once with a real authenticated client whose
// access tokens come from tokenURI. The fetch has to fail, or the push goes
// on to FCM.
func pushWithTokenEndpoint(t *testing.T, tokenURI string) *push.Result {
	t.Helper()
	return pushToDevicesWithTokenEndpoint(t, tokenURI, 1)[0]
}

func pushToDevicesWithTokenEndpoint(t *testing.T, tokenURI string, devices int) []*push.Result {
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

	queue := make(chan *push.DeliveryPoint, devices)
	for i := range devices {
		queue <- newTestDP(t, service, fmt.Sprintf("token-%d", i))
	}
	close(queue)
	answers := make(chan *push.Result, devices)
	service.Push(psp, queue, answers, &push.Notification{Data: map[string]string{"msg": "x"}})
	var results []*push.Result
	for result := range answers {
		results = append(results, result)
	}
	if len(results) != devices {
		t.Fatalf("got %d results for %d devices", len(results), devices)
	}
	return results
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

func TestDevicesShareAStalledTokenFetch(t *testing.T) {
	original := tokenFetchTimeout
	tokenFetchTimeout = 100 * time.Millisecond
	defer func() { tokenFetchTimeout = original }()

	var fetches atomic.Int32
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		fetches.Add(1)
		<-release
	}))
	defer server.Close()
	defer close(release)

	for _, result := range pushToDevicesWithTokenEndpoint(t, server.URL, 2*maxConcurrentPushes) {
		var timeout net.Error
		connectionErr, ok := result.Err.(*push.ConnectionError)
		if !ok || !errors.As(connectionErr.Err, &timeout) || !timeout.Timeout() {
			t.Errorf("result error = %T %v, want a ConnectionError that is a timeout", result.Err, result.Err)
		}
	}
	if got := fetches.Load(); got != 1 {
		t.Errorf("the devices waited for %d token requests in turn, want 1", got)
	}
}

type tokenSourceFunc func() (*oauth2.Token, error)

func (f tokenSourceFunc) Token() (*oauth2.Token, error) { return f() }

func TestRetryFetchesATokenAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		failure := errors.New("unavailable")
		fetcher := &tokenFetcher{source: tokenSourceFunc(func() (*oauth2.Token, error) { return nil, failure })}
		if _, err := fetcher.Token(); err != failure {
			t.Fatalf("error = %v, want %v", err, failure)
		}
		fetcher.source = tokenSourceFunc(func() (*oauth2.Token, error) { return &oauth2.Token{AccessToken: "new"}, nil })

		// The backend retries after 5 seconds, or after a Retry-After of 2 or more.
		time.Sleep(2 * time.Second)

		if token, err := fetcher.Token(); err != nil || token.AccessToken != "new" {
			t.Errorf("token = %v, error = %v, want the new token", token, err)
		}
	})
}
