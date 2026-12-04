package crypto

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHash(t *testing.T) {
	expectedHash := "b58bc5a76255a6966bc4dceb4538079c41da1ecf9fab6c757cf273874c4d238f"
	hash, err := Hash([]byte("payload"), "secretkey")
	require.NoError(t, err)
	assert.Equal(t, expectedHash, hash)
}
