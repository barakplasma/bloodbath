package llmsearch

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Fetch limits.
var (
	FetchTimeout      = 30 * time.Second
	DetectTimeout     = 10 * time.Second // asking a URL's server whether it's a Git repository
	MaxMultiFileBytes = int64(1 << 20)   // a file in a folder, zip or repository: larger ones are skipped (generated, data)
)

// httpClient fetches pages on Go's default transport, so a multitenant host's egress guard applies to it.
var httpClient = &http.Client{Timeout: FetchTimeout}

// readPage fetches a page source's URL and keeps it as one document. An unchanged page (its ETag, or its text) costs
// nothing.
func (s *service) readPage(b, src *core.Record, force bool) (string, error) {
	sp := specOf(src)
	ctx, cancel := context.WithTimeout(context.Background(), FetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sp.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "PocketOne-search/1")
	req.Header.Set("Accept", "text/markdown, text/plain;q=0.9, text/html;q=0.8, */*;q=0.1")
	etag := src.GetString("state")
	if etag != "" && !force {
		req.Header.Set("If-None-Match", etag)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetching %s: %w", sp.URL, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified {
		return etag, nil
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetching %s: %s", sp.URL, res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, MaxFileBytes+1))
	if err != nil {
		return "", err
	}
	if len(body) > MaxFileBytes {
		return "", tooLarge(fmt.Sprintf("%s is over %d MB", sp.URL, MaxFileBytes>>20))
	}
	ctype, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if !isText(body) {
		return "", fmt.Errorf("%s isn't text (%s)", sp.URL, ctype)
	}
	doc, err := pageText(ctx, page{Path: req.URL.Path, ContentType: ctype, Body: string(body)})
	if err != nil {
		return "", err
	}
	if err := s.syncDocs(b, src, []docIn{{name: sp.URL, text: doc.Text, kind: doc.Kind}}, force); err != nil {
		return "", err
	}
	return res.Header.Get("ETag"), nil
}
