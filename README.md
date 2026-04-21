# index-submitter

A small Go CLI that reads a sitemap (or sitemap index), submits each URL to
Google's Indexing API, and tracks already-submitted URLs in a CSV so reruns
don't waste your daily quota.

> **Heads up:** Google's [Indexing API policy](https://developers.google.com/search/apis/indexing-api/v3/quickstart)
> officially limits this API to `JobPosting` and `BroadcastEvent` structured
> data. Regular pages are outside the documented scope. The API usually
> accepts the requests anyway and many sites use it effectively, but Google
> can silently ignore or throttle submissions. For maximum safety, combine
> this with a `sitemaps.submit` call on each deploy.

## One-time setup

### 1. Create a Google Cloud project and enable the Indexing API

1. Go to the [Google Cloud Console](https://console.cloud.google.com/).
2. Click the project dropdown in the top bar → **New Project**.
3. Name it and click **Create**.
4. Select the new project from the dropdown.
5. Navigate to **APIs & Services → Library**.
6. Search for **Indexing API**, open it, and click **Enable**.

### 2. Create a service account and download a JSON key

1. Open **IAM & Admin → [Service Accounts](https://console.cloud.google.com/iam-admin/serviceaccounts)**.
2. Click **+ Create Service Account**.
3. Give it a name and click **Create and Continue**.
4. Skip the optional role grant and click **Done**.
5. Click the new service account, open the **Keys** tab.
6. Click **Add Key → Create new key → JSON → Create**. A JSON file downloads
   automatically — keep it safe and out of version control.
7. Copy the service account email (looks like
   `your-bot@your-project.iam.gserviceaccount.com`).

### 3. Grant the service account Owner access in Search Console

1. Open [Google Search Console](https://search.google.com/search-console) and
   select the property you want to submit URLs for. The property must be
   verified and owned by you.
2. Click **Settings** (gear icon, bottom left) → **Users and permissions**.
3. Click **Add user**, paste the service account email, and set permission to
   **Owner**. Lower permission levels won't work.
4. Click **Add**.

## Build

```sh
go mod tidy
go build -o bin/indexer ./cmd/indexer
```

## Run

```sh
./bin/indexer \
  -sitemap https://example.com/sitemap.xml \
  -credentials ./service-account.json \
  -tracker ./submitted_urls.csv \
  -pause 250ms
```

Flags:

- `-sitemap` — sitemap URL (leaf or index; sub-sitemaps are followed automatically).
- `-credentials` — path to the service account JSON key.
- `-tracker` — CSV file to record submitted URLs (default `submitted_urls.csv`).
- `-pause` — delay between submissions to be polite (default `250ms`).

The daily quota is 200 submissions. When the API returns 429 the CLI stops
with exit code 1; re-run tomorrow and it will pick up where it left off
thanks to the tracker CSV.
