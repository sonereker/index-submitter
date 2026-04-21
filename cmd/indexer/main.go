// Command indexer fetches URLs from a sitemap and submits each to the
// Google Indexing API, tracking submitted URLs in a local CSV so reruns
// don't waste your daily quota.
//
// Usage:
//
//	indexer \
//	  -sitemap https://example.com/sitemap.xml \
//	  -tracker submitted_urls.csv \
//	  -credentials ./service-account.json \
//	  [-pause 250ms]
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/oauth2/google"

	indexsubmitter "github.com/sonereker/index-submitter"
)

const indexingScope = "https://www.googleapis.com/auth/indexing"

func main() {
	var (
		sitemapURL  = flag.String("sitemap", "", "URL of the sitemap or sitemap index to read (required)")
		trackerPath = flag.String("tracker", "submitted_urls.csv", "CSV file used to track which URLs have been submitted")
		credsPath   = flag.String("credentials", "", "Path to service account JSON key (required)")
		pause       = flag.Duration("pause", 250*time.Millisecond, "Delay between submissions; pass 0 to disable")
	)
	flag.Parse()

	if *sitemapURL == "" || *credsPath == "" {
		flag.Usage()
		os.Exit(2)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	credBytes, err := os.ReadFile(*credsPath)
	if err != nil {
		log.Fatalf("read credentials: %v", err)
	}
	creds, err := google.CredentialsFromJSON(ctx, credBytes, indexingScope)
	if err != nil {
		log.Fatalf("parse credentials: %v", err)
	}
	httpClient := indexsubmitter.NewAuthenticatedClient(ctx, creds)

	urls, err := indexsubmitter.FetchSitemapURLs(ctx, httpClient, *sitemapURL)
	if err != nil {
		log.Fatalf("fetch sitemap: %v", err)
	}
	log.Printf("discovered %d URLs from %s", len(urls), *sitemapURL)

	tracker, err := indexsubmitter.NewTracker(*trackerPath)
	if err != nil {
		log.Fatalf("open tracker: %v", err)
	}

	submitter := indexsubmitter.NewSubmitter(httpClient)
	results := submitter.SubmitAll(ctx, urls, tracker.Snapshot(), *pause)

	var ok, limited, failed int
	for _, r := range results {
		switch {
		case r.OK():
			ok++
			if err := tracker.Record(r.URL); err != nil {
				log.Printf("record %s: %v", r.URL, err)
			}
			fmt.Printf("OK     %s\n", r.URL)
		case r.RateLimited():
			limited++
			fmt.Printf("LIMIT  %s — daily quota exceeded; resume tomorrow\n", r.URL)
		default:
			failed++
			fmt.Printf("FAIL   %s — status=%d err=%v\n", r.URL, r.StatusCode, r.Err)
		}
	}

	log.Printf("done: %d ok, %d failed, %d rate-limited", ok, failed, limited)
	if limited > 0 {
		os.Exit(1)
	}
}
