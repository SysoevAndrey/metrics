package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SysoevAndrey/metrics/internal/service/crypto"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWithHashingResponse(t *testing.T) {
	handler := func(chunks [][]byte, statusCode int) http.HandlerFunc {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if statusCode != 0 {
				w.WriteHeader(statusCode)
			}

			for _, chunk := range chunks {
				w.Write(chunk)
			}
		})
	}

	tests := []struct {
		name       string
		key        string
		chunks     [][]byte
		statusCode int
		wantCode   int
	}{
		{
			name: "adds hash header based on body (single Write call)",
			key:  "secretkey",
			chunks: [][]byte{
				[]byte("first"),
			},
			wantCode: 200,
		},
		{
			name: "adds hash header based on body (multiple Write call)",
			key:  "secretkey",
			chunks: [][]byte{
				[]byte("first"),
				[]byte("second"),
			},
			wantCode: 200,
		},
		{
			name: "skips hashing on missing key",
			chunks: [][]byte{
				[]byte("payload"),
			},
			wantCode: 200,
		},
		{
			name:       "skips hashing on missing body",
			chunks:     [][]byte{},
			key:        "secretkey",
			statusCode: 404,
			wantCode:   404,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := []byte{}
			for _, chunk := range tt.chunks {
				body = append(body, chunk...)
			}

			request := httptest.NewRequest(http.MethodGet, "/", nil)

			r := chi.NewRouter()
			r.Use(WithHashingResponse(tt.key))
			r.Get("/", handler(tt.chunks, tt.statusCode))

			w := httptest.NewRecorder()
			r.ServeHTTP(w, request)

			res := w.Result()

			assert.Equal(t, tt.wantCode, res.StatusCode)

			resBody, err := io.ReadAll(res.Body)
			defer res.Body.Close()
			require.NoError(t, err)
			assert.Equal(t, body, resBody)

			if len(tt.key) > 0 && len(resBody) > 0 {
				expectedHash, err := crypto.Hash(body, tt.key)
				require.NoError(t, err)

				hash := res.Header.Get("HashSHA256")
				assert.Equal(t, expectedHash, hash)
			}
		})
	}
}
