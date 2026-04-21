package indexsubmitter

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubmitter_Submit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		handlerCode  int
		handlerBody  string
		wantOK       bool
		wantLimited  bool
		wantStatus   int
		wantErrIsNil bool
	}{
		{
			name:         "200 OK is success",
			handlerCode:  http.StatusOK,
			handlerBody:  `{"urlNotificationMetadata":{}}`,
			wantOK:       true,
			wantStatus:   200,
			wantErrIsNil: true,
		},
		{
			name:        "429 marks rate limited",
			handlerCode: http.StatusTooManyRequests,
			handlerBody: `{"error":{"code":429,"message":"quota exceeded"}}`,
			wantLimited: true,
			wantStatus:  429,
		},
		{
			name:        "403 permission denied",
			handlerCode: http.StatusForbidden,
			handlerBody: `{"error":{"code":403,"message":"permission denied"}}`,
			wantStatus:  403,
		},
		{
			name:        "400 bad request",
			handlerCode: http.StatusBadRequest,
			handlerBody: `{"error":{"code":400,"message":"invalid url"}}`,
			wantStatus:  400,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)

				var payload map[string]string
				require.NoError(t, json.Unmarshal(body, &payload))
				assert.Equal(t, "https://example.com/page", payload["url"])
				assert.Equal(t, "URL_UPDATED", payload["type"])

				w.WriteHeader(tt.handlerCode)
				_, _ = w.Write([]byte(tt.handlerBody))
			}))
			t.Cleanup(srv.Close)

			s := NewSubmitter(srv.Client())
			s.endpoint = srv.URL

			got := s.Submit(context.Background(), "https://example.com/page", NotifyURLUpdated)
			assert.Equal(t, tt.wantStatus, got.StatusCode)
			assert.Equal(t, tt.wantOK, got.OK())
			assert.Equal(t, tt.wantLimited, got.RateLimited())
			if tt.wantErrIsNil {
				assert.NoError(t, got.Err)
			} else {
				assert.Error(t, got.Err)
			}
		})
	}
}

func TestSubmitter_SubmitAll(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		urls        []string
		done        map[string]bool
		failAfter   int32       // after N successful requests, return 429
		wantResults int         // number of Result entries expected
		wantOK      int         // how many OK
		wantLimited bool        // true if last result is rate-limited
	}{
		{
			name:        "all URLs succeed",
			urls:        []string{"https://a.test/1", "https://a.test/2", "https://a.test/3"},
			failAfter:   -1,
			wantResults: 3,
			wantOK:      3,
		},
		{
			name:        "skips already-done URLs",
			urls:        []string{"https://a.test/1", "https://a.test/2", "https://a.test/3"},
			done:        map[string]bool{"https://a.test/2": true},
			failAfter:   -1,
			wantResults: 2,
			wantOK:      2,
		},
		{
			name:        "stops on 429",
			urls:        []string{"https://a.test/1", "https://a.test/2", "https://a.test/3", "https://a.test/4"},
			failAfter:   2,
			wantResults: 3, // two OK + one 429
			wantOK:      2,
			wantLimited: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var count int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := atomic.AddInt32(&count, 1)
				if tt.failAfter >= 0 && n > tt.failAfter {
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = w.Write([]byte(`{"error":{"code":429}}`))
					return
				}
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{}`))
			}))
			t.Cleanup(srv.Close)

			s := NewSubmitter(srv.Client())
			s.endpoint = srv.URL

			results := s.SubmitAll(context.Background(), tt.urls, tt.done, 0)

			assert.Len(t, results, tt.wantResults)

			okCount := 0
			for _, r := range results {
				if r.OK() {
					okCount++
				}
			}
			assert.Equal(t, tt.wantOK, okCount)

			if tt.wantLimited {
				require.NotEmpty(t, results)
				assert.True(t, results[len(results)-1].RateLimited())
			}
		})
	}
}

func TestSubmitter_SubmitAll_RespectsContext(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)

	s := NewSubmitter(srv.Client())
	s.endpoint = srv.URL

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already canceled before we start

	urls := []string{"https://a.test/1", "https://a.test/2"}
	results := s.SubmitAll(ctx, urls, nil, 10*time.Millisecond)
	assert.Empty(t, results, "no submissions should occur when ctx is already canceled")
}

func TestSubmitter_Submit_TransportError(t *testing.T) {
	t.Parallel()

	// Build a client whose transport always fails.
	failing := &http.Client{Transport: failingTransport{}}
	s := NewSubmitter(failing)
	s.endpoint = "http://unreachable.invalid"

	got := s.Submit(context.Background(), "https://example.com", NotifyURLUpdated)
	assert.Error(t, got.Err)
	assert.False(t, got.OK())
}

type failingTransport struct{}

func (failingTransport) RoundTrip(_ *http.Request) (*http.Response, error) {
	return nil, &netErr{msg: "boom"}
}

type netErr struct{ msg string }

func (e *netErr) Error() string { return e.msg }

// sanity check: make sure our indexer endpoint constant is sensible.
func TestIndexingAPIEndpointIsHTTPS(t *testing.T) {
	t.Parallel()
	assert.True(t, strings.HasPrefix(indexingAPIEndpoint, "https://"))
	assert.Contains(t, indexingAPIEndpoint, "indexing.googleapis.com")
}
