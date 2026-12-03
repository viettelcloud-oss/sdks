package blockstorage_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/viettelcloud-oss/sdks/go/blockstorage"
	"github.com/viettelcloud-oss/sdks/go/core"
)

// A gateway can answer with an HTML page while it still sends
// Content-Type: application/json. The facade must return *APIError for every
// 4xx/5xx status, so that errors.Is works on the sentinel errors.
func TestNonJSONErrorBodyReturnsAPIError(t *testing.T) {
	const page = "<html>Bad Gateway</html>"
	tests := []struct {
		status   int
		sentinel error
	}{
		{http.StatusBadRequest, blockstorage.ErrValidation},
		{http.StatusUnauthorized, blockstorage.ErrUnauthorized},
		{http.StatusForbidden, blockstorage.ErrUnauthorized},
		{http.StatusNotFound, blockstorage.ErrNotFound},
		{http.StatusInternalServerError, blockstorage.ErrInternal},
		{http.StatusBadGateway, blockstorage.ErrInternal},
	}
	for _, tt := range tests {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(page))
			}))
			defer srv.Close()

			c, err := blockstorage.NewClient(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			params := blockstorage.GetVolumeParams{ProjectID: core.NewUUID()}

			checks := map[string]error{}
			_, checks["GetVolume"] = c.GetVolume(ctx, core.NewUUID(), params)
			checks["DeleteVolume"] = c.DeleteVolume(ctx, core.NewUUID(),
				blockstorage.DeleteVolumeParams(params))

			for op, err := range checks {
				var apiErr *blockstorage.APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("%s: got %T (%v), want *APIError", op, err, err)
				}
				if apiErr.StatusCode != tt.status {
					t.Errorf("%s: StatusCode = %d, want %d", op, apiErr.StatusCode, tt.status)
				}
				if string(apiErr.Raw) != page {
					t.Errorf("%s: Raw = %q, want %q", op, apiErr.Raw, page)
				}
				if !errors.Is(err, tt.sentinel) {
					t.Errorf("%s: errors.Is(err, %v) = false for %v", op, tt.sentinel, err)
				}
			}
		})
	}
}
