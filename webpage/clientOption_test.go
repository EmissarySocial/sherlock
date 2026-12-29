package webpage

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/benpate/derp"
	"github.com/stretchr/testify/require"
)

// TestWithTimeout confirms a timeout below one keeps the default, which a zero would turn into an
// immediate deadline
func TestWithTimeout(t *testing.T) {
	require.Equal(t, defaultTimeout, New(fakeClient{}).timeout)
	require.Equal(t, defaultTimeout, New(fakeClient{}, WithTimeout(0)).timeout)
	require.Equal(t, defaultTimeout, New(fakeClient{}, WithTimeout(-time.Second)).timeout)
	require.Equal(t, time.Nanosecond, New(fakeClient{}, WithTimeout(1)).timeout)
}

// TestWithUserAgent confirms the page is read under the given User-Agent
func TestWithUserAgent(t *testing.T) {

	var received atomic.Value

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Store(r.Header.Get("User-Agent"))
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(page("")))
	}))
	t.Cleanup(server.Close)

	inner := fakeClient{err: derp.BadGateway("", "not ActivityPub")}
	_, err := New(inner, WithAllowPrivateIPs(true), WithUserAgent("baker-street/221b")).Load(server.URL)

	require.Error(t, err)
	require.Equal(t, "baker-street/221b", received.Load())
}
