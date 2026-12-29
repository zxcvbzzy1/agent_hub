package localfs

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain/fault"
)

func TestBlobsSaveOpenDelete(t *testing.T) {
	blobs, err := Open(t.TempDir(), "files")
	require.NoError(t, err)
	id := uuid.NewString()
	size, digest, err := blobs.Save(t.Context(), id, strings.NewReader("hello"), 10)
	require.NoError(t, err)
	assert.Equal(t, int64(5), size)
	assert.Equal(t, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824", digest)

	content, err := blobs.Open(t.Context(), id)
	require.NoError(t, err)
	raw, err := io.ReadAll(content)
	require.NoError(t, err)
	require.NoError(t, content.Close())
	assert.Equal(t, "hello", string(raw))

	require.NoError(t, blobs.Delete(t.Context(), id))
	require.NoError(t, blobs.Delete(t.Context(), id), "重复删除不报错")
	_, err = blobs.Open(t.Context(), id)
	assert.True(t, fault.Is(err, fault.KindNotFound))
}

func TestBlobsRejectTooLargeAndLeaveNothing(t *testing.T) {
	root := t.TempDir()
	blobs, err := Open(root, "files")
	require.NoError(t, err)
	_, _, err = blobs.Save(t.Context(), uuid.NewString(), strings.NewReader("123456"), 5)
	assert.True(t, fault.Is(err, fault.KindTooLarge))
	shards, err := os.ReadDir(root + "/files")
	require.NoError(t, err)
	for _, shard := range shards {
		left, err := os.ReadDir(root + "/files/" + shard.Name())
		require.NoError(t, err)
		assert.Empty(t, left)
	}
}

func TestBlobsRejectPathAsID(t *testing.T) {
	blobs, err := Open(t.TempDir(), "files")
	require.NoError(t, err)
	_, err = blobs.Open(t.Context(), "../../etc/passwd")
	assert.True(t, fault.Is(err, fault.KindNotFound))
}
