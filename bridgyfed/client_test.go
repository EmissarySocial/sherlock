package bridgyfed

import (
	"errors"
	"testing"

	"github.com/EmissarySocial/hannibal/streams"
	"github.com/stretchr/testify/require"
)

// fakeClient is a streams.Client test double that records the id it was asked to
// load/delete and returns scripted values, so the bridgyfed routing logic can be
// exercised without any network access.
type fakeClient struct {
	loadedIDs  []string
	options    [][]any
	deletedIDs []string
	loadErr    error
	saveCalled bool
	rootSet    bool
}

func (c *fakeClient) Load(id string, options ...any) (streams.Document, error) {
	c.loadedIDs = append(c.loadedIDs, id)
	c.options = append(c.options, options)
	return streams.NilDocument(), c.loadErr
}

func (c *fakeClient) Delete(id string) error {
	c.deletedIDs = append(c.deletedIDs, id)
	return nil
}

func (c *fakeClient) Save(document streams.Document) error {
	c.saveCalled = true
	return nil
}

func (c *fakeClient) SetRootClient(rootClient streams.Client) {
	c.rootSet = true
}

func TestNew_DefaultHostname(t *testing.T) {
	client := New(&fakeClient{})
	require.Equal(t, "bsky.brid.gy", client.hostname)
}

func TestLooksLikeBluesky_FormatsHandle(t *testing.T) {
	client := New(&fakeClient{})

	// A bluesky-looking handle is rewritten into a Bridgy Fed WebFinger handle.
	ok, handle := client.looksLikeBluesky("alice.bsky.social")
	require.True(t, ok)
	require.Equal(t, "@alice.bsky.social@bsky.brid.gy", handle)

	// A leading "@" is preserved (not doubled).
	ok, handle = client.looksLikeBluesky("@bob.bsky.social")
	require.True(t, ok)
	require.Equal(t, "@bob.bsky.social@bsky.brid.gy", handle)

	// A non-bluesky value is returned unchanged.
	ok, handle = client.looksLikeBluesky("no:colons.here")
	require.False(t, ok)
	require.Equal(t, "no:colons.here", handle)
}

func TestLoad_BlueskyHandle_TriesBridgyHandleFirst(t *testing.T) {
	// A bluesky-looking id is first loaded via the rewritten Bridgy handle.
	inner := &fakeClient{}
	client := New(inner)

	_, err := client.Load("alice.bsky.social")
	require.NoError(t, err)
	require.Equal(t, []string{"@alice.bsky.social@bsky.brid.gy"}, inner.loadedIDs,
		"a bluesky handle must be loaded via the rewritten Bridgy handle")
}

func TestLoad_BlueskyHandle_FallsBackToOriginalOnError(t *testing.T) {
	// When the Bridgy handle load fails, the original id is retried down the stack.
	inner := &fakeClient{loadErr: errors.New("bridgy miss")}
	client := New(inner)

	_, _ = client.Load("alice.bsky.social")
	require.Equal(t, []string{"@alice.bsky.social@bsky.brid.gy", "alice.bsky.social"}, inner.loadedIDs,
		"a failed Bridgy load must fall back to the original id")
}

func TestLoad_NonBluesky_ForwardsUnchanged(t *testing.T) {
	// A value that does not look like Bluesky is forwarded to the inner client as-is.
	inner := &fakeClient{}
	client := New(inner)

	_, err := client.Load("https://example.com/users/alice")
	require.NoError(t, err)
	require.Equal(t, []string{"https://example.com/users/alice"}, inner.loadedIDs)
}

func TestDelete_BlueskyHandle_UsesBridgyHandle(t *testing.T) {
	inner := &fakeClient{}
	client := New(inner)

	require.NoError(t, client.Delete("alice.bsky.social"))
	require.Equal(t, []string{"@alice.bsky.social@bsky.brid.gy"}, inner.deletedIDs)
}

func TestSaveAndSetRootClient_ForwardToInner(t *testing.T) {
	inner := &fakeClient{}
	client := New(inner)

	require.NoError(t, client.Save(streams.NilDocument()))
	require.True(t, inner.saveCalled)

	client.SetRootClient(&fakeClient{})
	require.True(t, inner.rootSet)
}

// TestLoad_LeavesCallerOptionsAlone confirms the Accept header is added to a copy of the caller's
// options, even when their slice has room for one more
func TestLoad_LeavesCallerOptionsAlone(t *testing.T) {

	inner := &fakeClient{loadErr: errors.New("bridgy miss")}
	backing := []any{"first", "untouched"}

	_, _ = New(inner).Load("alice.bsky.social", backing[:1]...)

	require.Equal(t, []any{"first", "untouched"}, backing)
	require.Len(t, inner.options, 2)
	require.Len(t, inner.options[0], 2, "the Bridgy Fed lookup carries the Accept header")
	require.Equal(t, []any{"first"}, inner.options[1], "the fallback carries only the caller's options")
}
