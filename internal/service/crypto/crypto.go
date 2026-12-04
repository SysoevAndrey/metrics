package crypto

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
)

func Hash(value []byte, key string) (string, error) {
	h := hmac.New(sha256.New, []byte(key))

	if _, err := h.Write(value); err != nil {
		return "", err
	}

	hash := h.Sum(nil)

	return fmt.Sprintf("%x", hash), nil
}
