package litestream

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// The dashboard loads the restore part.
func TestScreenIsInTheDashboard(t *testing.T) {
	p := New(Config{Logger: quiet})
	defer p.Close(context.Background())
	ta := startTestApp(t, p, t.TempDir())
	defer ta.stop()
	rec := do(t, ta.handler, http.MethodGet, "/_/extensions.js", "", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "mount:settingsSection:litestream") {
		t.Fatalf("%d, without the restore part", rec.Code)
	}
}
