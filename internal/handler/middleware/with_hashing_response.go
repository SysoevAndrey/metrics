package middleware

import (
	"net/http"

	"github.com/SysoevAndrey/metrics/internal/logger"
	"github.com/SysoevAndrey/metrics/internal/service/crypto"
	"go.uber.org/zap"
)

type hashingResponseWriter struct {
	http.ResponseWriter
	key        string
	body       []byte
	statusCode int
}

func (hw *hashingResponseWriter) Write(b []byte) (int, error) {
	hw.body = append(hw.body, b...)
	return len(b), nil
}

func (hw *hashingResponseWriter) WriteHeader(statusCode int) {
	hw.statusCode = statusCode
}

func WithHashingResponse(key string) func(http.Handler) http.Handler {
	return func(h http.Handler) http.Handler {
		if len(key) == 0 {
			logger.Log.Info("skipping hashing response setup", zap.String("reason", "no key"))
			return h
		}

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hw := hashingResponseWriter{
				ResponseWriter: w,
				key:            key,
				body:           []byte{},
				statusCode:     200,
			}

			h.ServeHTTP(&hw, r)

			if len(hw.body) > 0 {
				hash, err := crypto.Hash(hw.body, hw.key)
				if err != nil {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}

				w.Header().Set("HashSHA256", hash)
			}

			w.WriteHeader(hw.statusCode)
			w.Write(hw.body)
		})
	}
}
