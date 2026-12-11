package middleware

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SysoevAndrey/metrics/internal/service/crypto"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithCheckingHash(t *testing.T) {
	tests := []struct {
		name       string
		bodySize   int
		serverKey  string
		clientKey  string
		wantStatus int
		wantCalls  int
	}{
		{
			name:       "checks key",
			bodySize:   128,
			serverKey:  "secretkey",
			clientKey:  "secretkey",
			wantStatus: 200,
			wantCalls:  1,
		},
		{
			name:       "returns 400 on key mismatch",
			bodySize:   128,
			serverKey:  "secretkey",
			clientKey:  "fakekey",
			wantStatus: 400,
			wantCalls:  0,
		},
		{
			name:       "returns 400 on missing client key",
			bodySize:   128,
			serverKey:  "secretkey",
			wantStatus: 400,
			wantCalls:  0,
		},
		{
			name:       "returns 413 on large body",
			bodySize:   maxBodySize + 1,
			serverKey:  "secretkey",
			clientKey:  "secretkey",
			wantStatus: 413,
			wantCalls:  0,
		},
		{
			name:       "skips check on missing server key",
			bodySize:   128,
			clientKey:  "secretkey",
			wantStatus: 200,
			wantCalls:  1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := make([]byte, tt.bodySize)

			calls := 0
			handler := func(w http.ResponseWriter, r *http.Request) {
				calls++
				bodyRaw, err := io.ReadAll(r.Body)
				if err != nil {
					w.WriteHeader(http.StatusInternalServerError)
					return
				}

				assert.Equal(t, body, bodyRaw)
				w.WriteHeader(http.StatusOK)
			}

			buf := bytes.NewBuffer(body)
			request := httptest.NewRequest(http.MethodPost, "/", buf)

			if len(tt.clientKey) > 0 {
				hash, err := crypto.Hash(body, tt.clientKey)
				require.NoError(t, err)
				request.Header.Set("HashSHA256", hash)
			}

			r := chi.NewRouter()
			r.Use(WithCheckingHash(tt.serverKey))
			r.Post("/", handler)

			w := httptest.NewRecorder()
			r.ServeHTTP(w, request)

			res := w.Result()

			assert.Equal(t, tt.wantStatus, res.StatusCode)
			assert.Equal(t, tt.wantCalls, calls)
		})
	}
}
