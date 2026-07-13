package product_pwa

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestManifestAndSW(t *testing.T) {
	mux := http.NewServeMux()
	Mount(mux, Config{
		Name:       "Test App",
		ShortName:  "Test",
		ThemeColor: "#ff4500",
		IconLetter: "T",
		IconRGB:    "255,69,0",
	})

	for _, path := range []string{"/manifest.webmanifest", "/sw.js", "/icon-192.png", "/icon-512.png", "/icon.svg", "/offline.html"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", path, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil)
	mux.ServeHTTP(rec, req)
	if ct := rec.Header().Get("Content-Type"); ct != "application/manifest+json" {
		t.Fatalf("manifest content-type = %q", ct)
	}
	if !contains(rec.Body.String(), `"short_name":"Test"`) {
		t.Fatalf("unexpected manifest body: %s", rec.Body.String())
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}