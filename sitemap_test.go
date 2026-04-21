package indexsubmitter

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchSitemapURLs(t *testing.T) {
	t.Parallel()

	const leafBody = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>https://example.com/a</loc></url>
  <url><loc>https://example.com/b</loc></url>
</urlset>`

	const emptyBody = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"></urlset>`

	// indexTpl points at two sub-sitemaps served by the same test server.
	const indexTpl = `<?xml version="1.0" encoding="UTF-8"?>
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <sitemap><loc>%s/leaf-a</loc></sitemap>
  <sitemap><loc>%s/leaf-b</loc></sitemap>
</sitemapindex>`

	tests := []struct {
		name       string
		path       string
		wantErr    bool
		wantURLs   []string
		wantLength int
	}{
		{
			name:       "leaf sitemap returns all locs",
			path:       "/leaf",
			wantURLs:   []string{"https://example.com/a", "https://example.com/b"},
			wantLength: 2,
		},
		{
			name:       "empty urlset returns no urls",
			path:       "/empty",
			wantLength: 0,
		},
		{
			name:       "sitemap index follows sub-sitemaps",
			path:       "/index",
			wantLength: 4, // two sub-sitemaps, each with 2 URLs
		},
		{
			name:    "404 returns error",
			path:    "/missing",
			wantErr: true,
		},
		{
			name:    "malformed xml returns error",
			path:    "/broken",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/leaf", "/leaf-a", "/leaf-b":
					_, _ = w.Write([]byte(leafBody))
				case "/empty":
					_, _ = w.Write([]byte(emptyBody))
				case "/index":
					_, _ = fmt.Fprintf(w, indexTpl, srv.URL, srv.URL)
				case "/broken":
					_, _ = w.Write([]byte("<not-xml>"))
				default:
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(srv.Close)

			got, err := FetchSitemapURLs(context.Background(), srv.Client(), srv.URL+tt.path)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Len(t, got, tt.wantLength)
			if tt.wantURLs != nil {
				assert.Equal(t, tt.wantURLs, got)
			}
		})
	}
}

func TestFetchSitemapURLs_NilClient(t *testing.T) {
	t.Parallel()

	_, err := FetchSitemapURLs(context.Background(), nil, "http://example.com/sitemap.xml")
	assert.Error(t, err)
}
