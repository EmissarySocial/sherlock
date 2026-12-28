package bridgyfed

import (
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/stretchr/testify/require"
)

// TestNilInnerClient confirms a Client with no inner client reports an error instead of panicking
func TestNilInnerClient(t *testing.T) {

	for name, client := range map[string]streams.Client{
		"New(nil)":       New(nil),
		"New(nil *fake)": New((*fakeClient)(nil)),
		"Client{}":       Client{},
	} {
		t.Run(name, func(t *testing.T) {
			require.NotPanics(t, func() { client.SetRootClient(nil) })

			_, err := client.Load("https://example.com/")
			require.Error(t, err)
			require.Error(t, client.Save(streams.NewDocument(map[string]any{})))
			require.Error(t, client.Delete("https://example.com/"))
		})
	}
}

// TestNew_NilOption confirms a nil option is skipped instead of panicking, and the others still apply
func TestNew_NilOption(t *testing.T) {

	require.NotPanics(t, func() {
		client := New(&fakeClient{}, nil, WithHostname("example.com"), nil)
		require.Equal(t, "example.com", client.hostname)
	})
}
