// Package apidocs serves the generated API documentation: Swagger UI at
// /swagger/ and the spec (docs/api/swagger.json, from `task swagger`) at
// /swagger/doc.json.
package apidocs

import (
	"io/fs"
	"net/http"

	httpSwagger "github.com/swaggo/http-swagger/v2"
)

// SpecFile is the spec's name in the docs file system.
const SpecFile = "swagger.json"

// contentSecurityPolicy relaxes the site-wide policy for Swagger UI only:
// its page uses inline scripts and styles and data: images. Everything is
// still loaded from this server.
const contentSecurityPolicy = "default-src 'self'; script-src 'self' 'unsafe-inline'; " +
	"style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'self'"

// Handler serves Swagger UI and the spec from docs, which holds
// swagger.json. Mount it under /swagger (sienna.Router.Mount strips the
// prefix).
func Handler(docs fs.FS) http.Handler {
	ui := httpSwagger.Handler(httpSwagger.URL("/swagger/doc.json"))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)

			return
		}

		switch r.URL.Path {
		case "/doc.json":
			spec, err := fs.ReadFile(docs, SpecFile)
			if err != nil {
				http.Error(w, "API documentation has not been generated; run task swagger.", http.StatusNotFound)
				return
			}

			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(spec)
		case "/", "":
			http.Redirect(w, r, "/swagger/index.html", http.StatusFound)
		default:
			w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
			ui.ServeHTTP(w, r)
		}
	})
}
