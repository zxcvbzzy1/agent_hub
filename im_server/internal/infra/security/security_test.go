package security

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArgon2idRoundTrip(t *testing.T) {
	hasher := Argon2id{}
	first, err := hasher.Hash("密码-secret")
	require.NoError(t, err)
	second, err := hasher.Hash("密码-secret")
	require.NoError(t, err)
	assert.NotEqual(t, first, second, "每次使用不同的盐")

	ok, err := hasher.Verify("密码-secret", first)
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = hasher.Verify("wrong", first)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestVerifyRejectsUnknownFormat(t *testing.T) {
	for _, hash := range []string{"", "abc", "$argon2i$v=19$m=1,t=1,p=1$YQ$YQ", "$argon2id$v=19$m=1,t=0,p=1$YQ$YQ"} {
		_, err := Argon2id{}.Verify("x", hash)
		assert.Error(t, err, hash)
	}
}

func TestTokensAreRandomAndDigestIsStable(t *testing.T) {
	a, err := Tokens{}.New()
	require.NoError(t, err)
	b, err := Tokens{}.New()
	require.NoError(t, err)
	assert.NotEqual(t, a, b)
	assert.Len(t, a, 43)
	assert.Equal(t, Tokens{}.Digest(a), Tokens{}.Digest(a))
	assert.NotContains(t, Tokens{}.Digest(a), a)
}
