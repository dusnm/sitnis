// Package ui serves the web UI (the SvelteKit app in ui/) on the app's
// own address.
//
// Two modes:
//   - Proxy: in development, requests go to the Vite dev server (task
//     ui:dev), for hot reload; Vite's reload websocket connects to Vite
//     directly.
//   - Files: the built app (task ui:build; in the Docker image,
//     /usr/share/sitnis/ui) is served from disk; paths that aren't files
//     get index.html, so the app's own routes work.
package ui

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

func init() {
	// The web app manifest (installing the app). Go's own table lacks it,
	// and the Docker image has no /etc/mime.types to fall back on.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// workerPolicy is the policy of the app's workers (the QR decoder): a
// worker gets its policy from its own script's response, not the page's,
// and compiling the decoder's WebAssembly needs 'wasm-unsafe-eval'.
const workerPolicy = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'"

// desktopIPC lets the Sitniš desktop app (desktop/, Tauri) reach its
// commands from this origin: Tauri's IPC is a fetch to ipc://localhost,
// or http://ipc.localhost on Windows. Browsers never connect there.
const desktopIPC = " ipc: http://ipc.localhost"

// Policy is the UI's Content-Security-Policy without its script-src,
// which is added per mode.
const Policy = "default-src 'self'; img-src 'self' blob: data:; media-src 'self' blob:; " +
	"style-src 'self' 'unsafe-inline'; connect-src 'self'" + desktopIPC + "; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"

// devPolicy allows what the Vite dev server needs: its inline scripts and
// its reload websocket.
const devPolicy = "default-src 'self'; script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval'; img-src 'self' blob: data:; media-src 'self' blob:; " +
	"style-src 'self' 'unsafe-inline'; connect-src 'self' ws: wss:" + desktopIPC + "; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"

// reserved are paths the app owns; the UI never answers them, so an
// unknown API path is a 404, not the app's page.
var reserved = []string{"/api/", "/.well-known/", "/swagger/"}

func isReserved(p string) bool {
	for _, r := range reserved {
		if strings.HasPrefix(p, r) {
			return true
		}
	}

	return false
}

// Proxy returns a handler forwarding to the Vite dev server at target.
func Proxy(target *url.URL) http.Handler {
	rp := httputil.NewSingleHostReverseProxy(target)
	rp.ModifyResponse = func(resp *http.Response) error {
		resp.Header.Set("Content-Security-Policy", devPolicy)
		return nil
	}

	rp.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) {
		http.Error(w, "The Vite dev server isn't running: start it with `task ui:dev`.", http.StatusBadGateway)
	}

	return guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The proxy adds Vite's headers to those already set; drop the
		// app's default policy, or the browser would enforce both.
		w.Header().Del("Content-Security-Policy")
		rp.ServeHTTP(w, r)
	}))
}

// Files returns a handler serving the built app from dir.
func Files(dir string) http.Handler {
	fsys := os.DirFS(dir)
	files := http.FileServerFS(fsys)

	return guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(fsys, name); err == nil && !info.IsDir() && name != "index.html" {
			// Hashed build output never changes under the same name;
			// everything else is checked again on each load.
			if strings.HasPrefix(name, "_app/immutable/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}

			if strings.HasPrefix(name, "_app/immutable/workers/") && strings.HasSuffix(name, ".js") {
				w.Header().Set("Content-Security-Policy", workerPolicy)
			}

			files.ServeHTTP(w, r)
			return
		}

		// An app route (or /): the app's page, with its inline scripts'
		// hashes allowed.
		page, err := os.ReadFile(filepath.Join(dir, "index.html"))
		if errors.Is(err, fs.ErrNotExist) {
			http.Error(w, "The UI isn't built: run `task ui:build`, or set APP_UI_DEV_URL and run `task ui:dev`.", http.StatusNotFound)
			return
		}

		if err != nil {
			http.Error(w, "Reading the UI failed.", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Security-Policy", PolicyFor(page))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		// The camera scans receipts; nothing else is used.
		w.Header().Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
		_, _ = w.Write(page)
	}))
}

// guard keeps the UI to GET and HEAD and out of the app's paths.
func guard(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isReserved(r.URL.Path) {
			http.NotFound(w, r)
			return
		}

		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)

			return
		}

		h.ServeHTTP(w, r)
	})
}

var inlineScript = regexp.MustCompile(`(?s)<script(\s[^>]*)?>(.*?)</script>`)

// PolicyFor returns the strict policy for a page, allowing exactly its
// inline scripts by hash.
func PolicyFor(page []byte) string {
	src := []string{"'self'"}
	for _, m := range inlineScript.FindAllSubmatch(page, -1) {
		if strings.Contains(string(m[1]), "src=") || len(strings.TrimSpace(string(m[2]))) == 0 {
			continue
		}

		sum := sha256.Sum256(m[2])
		src = append(src, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}

	return Policy + "; script-src " + strings.Join(src, " ")
}
