package indexsubmitter

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
)

// Sitemap parsing supports both sitemap indexes (with nested <sitemap> entries)
// and leaf sitemaps (with <url> entries). Sub-sitemaps are followed recursively.

type sitemapIndex struct {
	XMLName  xml.Name      `xml:"sitemapindex"`
	Sitemaps []sitemapLoc  `xml:"sitemap"`
}

type urlSet struct {
	XMLName xml.Name `xml:"urlset"`
	URLs    []urlLoc `xml:"url"`
}

type sitemapLoc struct {
	Loc string `xml:"loc"`
}

type urlLoc struct {
	Loc string `xml:"loc"`
}

// FetchSitemapURLs fetches a sitemap (or sitemap index) and returns all
// page URLs, recursively following any sub-sitemaps. The provided httpClient
// must not be nil; pass http.DefaultClient if you don't have a custom one.
func FetchSitemapURLs(ctx context.Context, httpClient *http.Client, sitemapURL string) ([]string, error) {
	if httpClient == nil {
		return nil, fmt.Errorf("httpClient must not be nil")
	}

	body, err := fetch(ctx, httpClient, sitemapURL)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", sitemapURL, err)
	}

	// Try to parse as a sitemap index first.
	var idx sitemapIndex
	if err := xml.Unmarshal(body, &idx); err == nil && len(idx.Sitemaps) > 0 {
		var all []string
		for _, sm := range idx.Sitemaps {
			child, err := FetchSitemapURLs(ctx, httpClient, sm.Loc)
			if err != nil {
				return nil, err
			}
			all = append(all, child...)
		}
		return all, nil
	}

	// Otherwise treat as a leaf urlset.
	var set urlSet
	if err := xml.Unmarshal(body, &set); err != nil {
		return nil, fmt.Errorf("parse urlset %s: %w", sitemapURL, err)
	}
	out := make([]string, 0, len(set.URLs))
	for _, u := range set.URLs {
		if u.Loc != "" {
			out = append(out, u.Loc)
		}
	}
	return out, nil
}

func fetch(ctx context.Context, c *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}
