package middleware

import (
	"bytes"
	"crypto/hmac"
	"io"
	"net/http"

	"github.com/SysoevAndrey/metrics/internal/logger"
	"github.com/SysoevAndrey/metrics/internal/service/crypto"
	"go.uber.org/zap"
)

func WithCheckingHash(key string) func(http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		if len(key) == 0 {
			logger.Log.Info("skipping hash check setup", zap.String("reason", "no key"))
			return h
		}

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestHash := r.Header.Get("HashSHA256")
			if len(requestHash) == 0 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			body, err := io.ReadAll(r.Body)
			if err != nil {
				logger.Log.Error("failed to read request body", zap.Error(err))
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			r.Body.Close()

			calculatedHash, err := crypto.Hash(body, key)
			if err != nil {
				logger.Log.Error("failed to create hash for body", zap.Error(err))
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			if !hmac.Equal([]byte(requestHash), []byte(calculatedHash)) {
				logger.Log.Info(
					"hash check failed",
					zap.String("request", requestHash),
					zap.String("calculated", calculatedHash),
				)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			r.Body = io.NopCloser(bytes.NewBuffer(body))
			h.ServeHTTP(w, r)
		})
	}
}
