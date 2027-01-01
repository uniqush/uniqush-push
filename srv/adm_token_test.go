package srv

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/uniqush/uniqush-push/push"
)

// fakeAmazon issues "token-1", "token-2" and so on, to whoever knows the client
// secret.
type fakeAmazon struct {
	mu        sync.Mutex
	secret    string
	expiresIn int
	reason    string // the failure every message gets, if any
	issued    int
	used      []string // the token of each message
}

func (f *fakeAmazon) RoundTrip(r *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	respond := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
	if r.URL.String() == admTokenURL {
		form, err := url.ParseQuery(string(body))
		if err != nil {
			return nil, err
		}
		if form.Get("client_secret") != f.secret {
			return respond(http.StatusUnauthorized, `{"error":"invalid_client"}`)
		}
		f.issued++
		return respond(http.StatusOK, fmt.Sprintf(`{"access_token":"token-%d","expires_in":%d,"token_type":"bearer"}`, f.issued, f.expiresIn))
	}
	f.used = append(f.used, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if f.reason != "" {
		return respond(http.StatusBadRequest, fmt.Sprintf(`{"reason":%q}`, f.reason))
	}
	return respond(http.StatusOK, `{}`)
}

type admTokenTest struct {
	t       *testing.T
	amazon  *fakeAmazon
	service *admPushService
	manager *push.PushServiceManager
}

func newADMTokenTest(t *testing.T, amazon *fakeAmazon) *admTokenTest {
	service := newADMPushService(&http.Client{Transport: amazon})
	t.Cleanup(func() { close(service.pspLock) })
	manager := new(push.PushServiceManager)
	manager.ClearAllPushServiceTypesForUnitTest()
	if err := manager.RegisterPushServiceType(service); err != nil {
		t.Fatal(err)
	}
	return &admTokenTest{t, amazon, service, manager}
}

func (a *admTokenTest) provider(service, secret string) *push.PushServiceProvider {
	a.t.Helper()
	psp, err := a.manager.BuildPushServiceProviderFromMap(map[string]string{
		"pushservicetype": "adm", "service": service, "clientid": "client", "clientsecret": secret,
	})
	if err != nil {
		a.t.Fatal(err)
	}
	return psp
}

// push sends to one device, and returns its result and the provider updates.
func (a *admTokenTest) push(psp *push.PushServiceProvider) (result *push.Result, updates []*push.PushServiceProvider) {
	dp, err := a.manager.BuildDeliveryPointFromMap(map[string]string{
		"pushservicetype": "adm", "service": psp.FixedData["service"], "subscriber": "alice", "regid": "device",
	})
	if err != nil {
		a.t.Error(err)
		return nil, nil
	}
	queue := make(chan *push.DeliveryPoint, 1)
	queue <- dp
	close(queue)
	results := make(chan *push.Result)
	go a.service.Push(psp, queue, results, &push.Notification{Data: map[string]string{"msg": "hello"}})
	for r := range results {
		if update, ok := r.Err.(*push.PushServiceProviderUpdate); ok {
			// The backend stores it while devices are still being sent to.
			update.Provider.Marshal()
			updates = append(updates, update.Provider)
			continue
		}
		result = r
	}
	return result, updates
}

func (a *admTokenTest) expectTokens(want ...string) {
	a.t.Helper()
	a.amazon.mu.Lock()
	defer a.amazon.mu.Unlock()
	if got := strings.Join(a.amazon.used, " "); got != strings.Join(want, " ") {
		a.t.Errorf("messages were sent with tokens %q, want %q", got, want)
	}
}

func TestADMServicesSharingAClientIDKeepTheirProviders(t *testing.T) {
	a := newADMTokenTest(t, &fakeAmazon{secret: "secret", expiresIn: 3600, reason: "Unregistered"})
	for _, service := range []string{"free", "paid"} {
		psp := a.provider(service, "secret")
		result, _ := a.push(psp)
		if result.Provider.Name() != psp.Name() {
			t.Errorf("%s: the result names provider %s, want %s", service, result.Provider.Name(), psp.Name())
		}
		update, ok := result.Err.(*push.UnsubscribeUpdate)
		if !ok {
			t.Fatalf("%s: got %v, want an unsubscribe", service, result.Err)
		}
		if got := update.Provider.FixedData["service"]; got != service {
			t.Errorf("the device of service %q would be removed from %q", service, got)
		}
	}
	a.expectTokens("token-1", "token-1")
}

func TestADMRotatedSecret(t *testing.T) {
	// The token is due for a refresh at once, so the second push needs one.
	a := newADMTokenTest(t, &fakeAmazon{secret: "old", expiresIn: 60})
	if result, _ := a.push(a.provider("test", "old")); result.Err != nil {
		t.Fatal(result.Err)
	}
	a.amazon.secret = "new"
	if result, _ := a.push(a.provider("test", "new")); result.Err != nil {
		t.Errorf("push with the new secret: %v", result.Err)
	}
	a.expectTokens("token-1", "token-2")
}

func TestADMConcurrentPushes(t *testing.T) {
	for _, c := range []struct {
		name      string
		expiresIn int
		issued    int
	}{
		{"one token", 3600, 1},
		{"a refresh every push", 60, 200},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newADMTokenTest(t, &fakeAmazon{secret: "secret", expiresIn: c.expiresIn})
			// One provider, as retries of several devices of a push share theirs.
			psp := a.provider("test", "secret")
			var wg sync.WaitGroup
			for range 20 {
				wg.Go(func() {
					for range 10 {
						if result, _ := a.push(psp); result == nil || result.Err != nil {
							t.Errorf("push failed: %+v", result)
						}
					}
				})
			}
			wg.Wait()
			if a.amazon.issued != c.issued {
				t.Errorf("requested %d tokens, want %d", a.amazon.issued, c.issued)
			}
		})
	}
}

func TestADMFailedTokenRequest(t *testing.T) {
	a := newADMTokenTest(t, &fakeAmazon{secret: "other", expiresIn: 3600})
	psp := a.provider("test", "secret")
	result, updates := a.push(psp)
	if _, ok := result.Err.(*push.BadPushServiceProvider); !ok || result.Provider != psp || len(updates) != 0 {
		t.Errorf("got %v and %d updates, want a bad provider and none", result.Err, len(updates))
	}
	a.expectTokens()

	// The failure is not remembered.
	a.amazon.secret = "secret"
	if result, _ = a.push(psp); result.Err != nil {
		t.Error(result.Err)
	}
	a.expectTokens("token-1")
}

func TestADMTokenIsStoredWithTheProvider(t *testing.T) {
	const fixed = `adm:[{"clientid":"client","clientsecret":"secret","service":"test"},`
	a := newADMTokenTest(t, &fakeAmazon{secret: "secret", expiresIn: 3600})
	psp := a.provider("test", "secret")
	earliest := time.Now().Unix() + 3600 - 60
	_, updates := a.push(psp)
	if len(updates) != 1 {
		t.Fatalf("got %d updates, want 1", len(updates))
	}
	stored := updates[0]
	expire := stored.VolatileData["expire"]
	if expire < fmt.Sprint(earliest) || expire > fmt.Sprint(earliest+60) {
		t.Errorf("expire = %s, want about %d", expire, earliest)
	}
	want := fixed + `{"expire":"` + expire + `","token":"token-1","type":"bearer"}]`
	if got := string(stored.Marshal()); got != want {
		t.Errorf("stored provider = %s, want %s", got, want)
	}
	if stored.Name() != psp.Name() {
		t.Errorf("stored as %s, want %s", stored.Name(), psp.Name())
	}
	if got := string(psp.Marshal()); got != fixed+`{}]` {
		t.Errorf("the caller's provider became %s", got)
	}

	// After a restart, a stored token is used until it expires.
	for _, c := range []struct {
		expire time.Time
		want   string
	}{
		{time.Now().Add(time.Hour), "stored"},
		{time.Now().Add(-time.Second), "token-1"},
	} {
		a = newADMTokenTest(t, &fakeAmazon{secret: "secret", expiresIn: 3600})
		psp = a.provider("test", "secret")
		psp.VolatileData["token"] = "stored"
		psp.VolatileData["expire"] = fmt.Sprint(c.expire.Unix())
		if result, _ := a.push(psp); result.Err != nil {
			t.Error(result.Err)
		}
		a.expectTokens(c.want)
	}
}

func TestADMFailedExchangeDoesNotMaskStoredToken(t *testing.T) {
	a := newADMTokenTest(t, &fakeAmazon{secret: "other", expiresIn: 3600})
	if result, _ := a.push(a.provider("first", "secret")); result.Err == nil {
		t.Fatal("expected the token request to fail")
	}
	psp := a.provider("second", "secret")
	psp.VolatileData["token"] = "stored"
	psp.VolatileData["expire"] = fmt.Sprint(time.Now().Add(time.Hour).Unix())
	if result, _ := a.push(psp); result.Err != nil {
		t.Fatal(result.Err)
	}
	a.expectTokens("stored")
}
