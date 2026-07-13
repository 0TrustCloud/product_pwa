package product_pwa

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Config describes a product installable web app.
type Config struct {
	Name            string
	ShortName       string
	Description     string
	ThemeColor      string
	BackgroundColor string
	StartURL        string
	Scope           string
	CacheVersion    string
	// UIRoot is the on-disk directory for optional static PWA assets (offline.html, custom icons).
	UIRoot string
	// IconLetter is drawn on generated PNG icons when icon-192.png is not on disk.
	IconLetter string
	// IconRGB is the background color for generated icons (e.g. "255,69,0").
	IconRGB string
	// AppleTouchIcon is an optional existing icon path relative to UIRoot (e.g. "jimmy.png").
	AppleTouchIcon string
	// Precache lists extra URLs for the service worker install step.
	Precache []string
}

func (c Config) normalized() Config {
	if strings.TrimSpace(c.ShortName) == "" {
		c.ShortName = c.Name
	}
	if strings.TrimSpace(c.Description) == "" {
		c.Description = c.Name + " — installable web app"
	}
	if strings.TrimSpace(c.ThemeColor) == "" {
		c.ThemeColor = "#191919"
	}
	if strings.TrimSpace(c.BackgroundColor) == "" {
		c.BackgroundColor = c.ThemeColor
	}
	if strings.TrimSpace(c.StartURL) == "" {
		c.StartURL = "/"
	}
	if strings.TrimSpace(c.Scope) == "" {
		c.Scope = "/"
	}
	if strings.TrimSpace(c.CacheVersion) == "" {
		c.CacheVersion = "1"
	}
	if strings.TrimSpace(c.IconLetter) == "" {
		c.IconLetter = strings.ToUpper(string([]rune(c.ShortName)[:1]))
	}
	if strings.TrimSpace(c.IconRGB) == "" {
		c.IconRGB = "25,25,25"
	}
	return c
}

type manifest struct {
	Name            string         `json:"name"`
	ShortName       string         `json:"short_name"`
	Description     string         `json:"description"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	Display         string         `json:"display"`
	ThemeColor      string         `json:"theme_color"`
	BackgroundColor string         `json:"background_color"`
	Icons           []manifestIcon `json:"icons"`
}

type manifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose,omitempty"`
}

// Mount registers manifest, service worker, icons, and offline shell routes.
func Mount(mux *http.ServeMux, cfg Config) {
	cfg = cfg.normalized()
	cacheName := sanitizeCacheName(cfg.Name) + "-v" + cfg.CacheVersion

	mux.HandleFunc("GET /manifest.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		icons := []manifestIcon{
			{Src: "/icon-192.png", Sizes: "192x192", Type: "image/png", Purpose: "any"},
			{Src: "/icon-512.png", Sizes: "512x512", Type: "image/png", Purpose: "any"},
			{Src: "/icon-512.png", Sizes: "512x512", Type: "image/png", Purpose: "maskable"},
		}
		if custom := cfg.customIcon("/icon.svg"); custom != "" {
			icons = append(icons, manifestIcon{Src: "/icon.svg", Sizes: "any", Type: "image/svg+xml", Purpose: "any"})
		}
		doc := manifest{
			Name:            cfg.Name,
			ShortName:       cfg.ShortName,
			Description:     cfg.Description,
			StartURL:        cfg.StartURL,
			Scope:           cfg.Scope,
			Display:         "standalone",
			ThemeColor:      cfg.ThemeColor,
			BackgroundColor: cfg.BackgroundColor,
			Icons:           icons,
		}
		w.Header().Set("Content-Type", "application/manifest+json")
		_ = json.NewEncoder(w).Encode(doc)
	})

	mux.HandleFunc("GET /pwa-register.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(`if('serviceWorker'in navigator){navigator.serviceWorker.register('/sw.js').catch(function(){});}`))
	})

	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		precache := []string{"/", "/offline.html", "/manifest.webmanifest", "/icon-192.png", "/icon-512.png"}
		precache = append(precache, cfg.Precache...)
		raw, _ := json.Marshal(precache)
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = fmt.Fprintf(w, serviceWorkerJS, cacheName, string(raw))
	})

	mux.HandleFunc("GET /icon-192.png", func(w http.ResponseWriter, r *http.Request) {
		serveIcon(w, r, cfg, 192)
	})
	mux.HandleFunc("GET /icon-512.png", func(w http.ResponseWriter, r *http.Request) {
		serveIcon(w, r, cfg, 512)
	})
	mux.HandleFunc("GET /icon.svg", func(w http.ResponseWriter, r *http.Request) {
		if path := cfg.customIcon("icon.svg"); path != "" {
			serveStatic(w, r, path, "image/svg+xml")
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = fmt.Fprint(w, defaultSVG(cfg))
	})
	mux.HandleFunc("GET /offline.html", func(w http.ResponseWriter, r *http.Request) {
		if path := cfg.customIcon("offline.html"); path != "" {
			serveStatic(w, r, path, "text/html; charset=utf-8")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, offlineHTML, cfg.Name, cfg.Name)
	})
}

// AppleTouchIconHref returns the best apple-touch-icon URL for layout templates.
func AppleTouchIconHref(cfg Config) string {
	cfg = cfg.normalized()
	if strings.TrimSpace(cfg.AppleTouchIcon) != "" {
		if cfg.customIcon(cfg.AppleTouchIcon) != "" {
			return "/" + strings.TrimPrefix(cfg.AppleTouchIcon, "/")
		}
	}
	return "/icon-192.png"
}

func (c Config) customIcon(name string) string {
	if strings.TrimSpace(c.UIRoot) == "" {
		return ""
	}
	path := filepath.Join(c.UIRoot, name)
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		return path
	}
	return ""
}

func serveStatic(w http.ResponseWriter, r *http.Request, path, contentType string) {
	w.Header().Set("Content-Type", contentType)
	http.ServeFile(w, r, path)
}

func serveIcon(w http.ResponseWriter, r *http.Request, cfg Config, size int) {
	if custom := cfg.customIcon(fmt.Sprintf("icon-%d.png", size)); custom != "" {
		w.Header().Set("Content-Type", "image/png")
		http.ServeFile(w, r, custom)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_ = png.Encode(w, renderIcon(cfg, size))
}

func renderIcon(cfg Config, size int) image.Image {
	r, g, b := 25, 25, 25
	if parts := strings.Split(cfg.IconRGB, ","); len(parts) == 3 {
		_, _ = fmt.Sscanf(strings.TrimSpace(parts[0]), "%d", &r)
		_, _ = fmt.Sscanf(strings.TrimSpace(parts[1]), "%d", &g)
		_, _ = fmt.Sscanf(strings.TrimSpace(parts[2]), "%d", &b)
	}
	bg := color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.Set(x, y, bg)
		}
	}
	letter := strings.ToUpper(cfg.IconLetter)
	if letter == "" {
		letter = "?"
	}
	drawLetter(img, letter, size)
	return img
}

func drawLetter(img *image.RGBA, letter string, size int) {
	white := color.RGBA{255, 255, 255, 255}
	cell := size / 8
	if cell < 4 {
		cell = 4
	}
	patterns := bitmapLetters()
	pat, ok := patterns[letter]
	if !ok {
		pat = patterns["?"]
	}
	rows := len(pat)
	cols := len(pat[0])
	scale := size / (cols*cell + cell*2)
	if scale < 1 {
		scale = 1
	}
	block := cell * scale
	offsetX := (size - cols*block) / 2
	offsetY := (size - rows*block) / 2
	for y, row := range pat {
		for x, ch := range row {
			if ch != '1' {
				continue
			}
			for dy := 0; dy < block; dy++ {
				for dx := 0; dx < block; dx++ {
					img.Set(offsetX+x*block+dx, offsetY+y*block+dy, white)
				}
			}
		}
	}
}

func bitmapLetters() map[string][]string {
	return map[string][]string{
		"W": {
			"1000001",
			"1000001",
			"1000001",
			"1001001",
			"1001001",
			"1010101",
			"1010101",
			"1100110",
			"0100010",
		},
		"M": {
			"1000001",
			"1100011",
			"1010101",
			"1001001",
			"1000001",
			"1000001",
			"1000001",
			"1000001",
			"1000001",
		},
		"D": {
			"1111100",
			"1000010",
			"1000001",
			"1000001",
			"1000001",
			"1000001",
			"1000001",
			"1000010",
			"1111100",
		},
		"B": {
			"1111100",
			"1000010",
			"1000010",
			"1111100",
			"1000010",
			"1000010",
			"1000010",
			"1000010",
			"1111100",
		},
		"?": {
			"0111110",
			"1000001",
			"0000010",
			"0000100",
			"0001000",
			"0010000",
			"0010000",
			"0000000",
			"0010000",
		},
	}
}

func defaultSVG(cfg Config) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512"><rect width="512" height="512" rx="96" fill="%s"/><text x="50%%" y="54%%" dominant-baseline="middle" text-anchor="middle" font-family="Segoe UI, system-ui, sans-serif" font-size="280" font-weight="700" fill="#ffffff">%s</text></svg>`, cfg.ThemeColor, cfg.IconLetter)
}

func sanitizeCacheName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	for _, ch := range name {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			b.WriteRune(ch)
		} else if ch == ' ' || ch == '-' || ch == '_' {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "app"
	}
	return out
}

const offlineHTML = `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title>
<style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#191919;color:#e7e9ea;font-family:system-ui,sans-serif;text-align:center;padding:24px}</style>
</head><body><div><h1>You're offline</h1><p>Reconnect to continue using %s.</p></div></body></html>`

const serviceWorkerJS = `const CACHE = %q;
const PRECACHE = %s;

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE).then((cache) => cache.addAll(PRECACHE)).then(() => self.skipWaiting())
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k)))
    ).then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', (event) => {
  if (event.request.method !== 'GET') return;
  const url = new URL(event.request.url);
  if (url.origin !== self.location.origin) return;

  if (event.request.mode === 'navigate') {
    event.respondWith(
      fetch(event.request).catch(() => caches.match('/offline.html'))
    );
    return;
  }

  const path = url.pathname;
  if (/\.(js|css|png|svg|webmanifest|woff2?)$/i.test(path) || path === '/offline.html') {
    event.respondWith(
      caches.match(event.request).then((cached) => {
        if (cached) return cached;
        return fetch(event.request).then((res) => {
          if (!res || res.status !== 200) return res;
          const copy = res.clone();
          caches.open(CACHE).then((cache) => cache.put(event.request, copy));
          return res;
        });
      })
    );
  }
});
`