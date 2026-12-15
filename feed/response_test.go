package feed

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestResponse_MaxAge(t *testing.T) {

	check := func(cacheControl string, expected time.Duration) {
		t.Helper()
		header := http.Header{}
		header.Set("Cache-Control", cacheControl)
		require.Equal(t, expected, Response{Header: header}.MaxAge(), cacheControl)
	}

	check("max-age=60", time.Minute)
	check("public, max-age=3600", time.Hour)
	check("MAX-AGE=5", 5*time.Second)
	check(`max-age="30"`, 30*time.Second)
	check("s-maxage=10", 0)
	check("no-cache", 0)
	check("max-age=-5", 0)
	check("max-age=soon", 0)
	check("max-age=99999999999999999999", 0)
	check("", 0)
}

func TestResponse_ZeroValue(t *testing.T) {

	// A Response with no headers answers every question with nothing
	response := Response{}

	require.Empty(t, response.ETag())
	require.Empty(t, response.LastModified())
	require.Zero(t, response.MaxAge())
}
