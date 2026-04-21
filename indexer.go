package indexsubmitter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Google Indexing API endpoint for URL notifications.
const indexingAPIEndpoint = "https://indexing.googleapis.com/v3/urlNotifications:publish"

// NotificationType is the kind of change being notified to Google.
type NotificationType string

const (
	NotifyURLUpdated NotificationType = "URL_UPDATED"
	NotifyURLDeleted NotificationType = "URL_DELETED"
)

// Result captures the outcome of a single submission.
type Result struct {
	URL        string
	StatusCode int
	Err        error
}

// OK reports whether the submission was accepted by Google.
func (r Result) OK() bool { return r.Err == nil && r.StatusCode == http.StatusOK }

// RateLimited reports whether the API rejected the submission with a 429.
func (r Result) RateLimited() bool { return r.StatusCode == http.StatusTooManyRequests }

// Submitter posts individual URLs to the Indexing API. It is safe for
// concurrent use by multiple goroutines as long as the underlying
// httpClient is safe for concurrent use (http.Client is).
type Submitter struct {
	// httpClient must be an *http.Client pre-authenticated with the
	// "https://www.googleapis.com/auth/indexing" OAuth2 scope. Use
	// golang.org/x/oauth2/google to build one from a service account.
	httpClient *http.Client
	endpoint   string
}

// NewSubmitter constructs a Submitter with the given authenticated client.
func NewSubmitter(httpClient *http.Client) *Submitter {
	return &Submitter{httpClient: httpClient, endpoint: indexingAPIEndpoint}
}

// Submit notifies Google of a change to a single URL.
func (s *Submitter) Submit(ctx context.Context, url string, kind NotificationType) Result {
	body, _ := json.Marshal(map[string]string{"url": url, "type": string(kind)})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return Result{URL: url, Err: err}
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return Result{URL: url, Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		return Result{
			URL:        url,
			StatusCode: resp.StatusCode,
			Err:        fmt.Errorf("indexing api: %s", string(raw)),
		}
	}
	return Result{URL: url, StatusCode: resp.StatusCode}
}

// SubmitAll submits every URL, skipping any already present in `done`, and
// returns the per-URL results. It stops early on the first rate-limited
// response so the caller can resume on the next day's quota.
//
// between is an optional pause between submissions to be polite to Google.
// Pass 0 to submit as fast as the API allows.
func (s *Submitter) SubmitAll(ctx context.Context, urls []string, done map[string]bool, between time.Duration) []Result {
	var results []Result
	for i, u := range urls {
		if done[u] {
			continue
		}
		if ctx.Err() != nil {
			return results
		}
		r := s.Submit(ctx, u, NotifyURLUpdated)
		results = append(results, r)
		if r.RateLimited() {
			return results
		}
		if between > 0 && i < len(urls)-1 {
			select {
			case <-ctx.Done():
				return results
			case <-time.After(between):
			}
		}
	}
	return results
}
