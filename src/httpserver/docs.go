package httpserver

import (
	"embed"
	"net/http"

	"connect.local/api/contracts"
)

//go:embed swagger/*
var swaggerFiles embed.FS

func registerDocs(mux *http.ServeMux) {
	mux.HandleFunc("GET /docs", serveDocs)
	mux.HandleFunc("GET /docs/{path...}", serveDocs)
}

func serveDocs(w http.ResponseWriter, r *http.Request) {
	var data []byte
	var err error
	contentType := ""
	switch r.URL.Path {
	case "/docs", "/docs/":
		data, err = swaggerFiles.ReadFile("swagger/index.html")
		contentType = "text/html; charset=utf-8"
	case "/docs/swagger-ui.css":
		data, err = swaggerFiles.ReadFile("swagger/swagger-ui.css")
		contentType = "text/css; charset=utf-8"
	case "/docs/swagger-ui-bundle.js", "/docs/swagger-ui-standalone-preset.js", "/docs/init.js":
		data, err = swaggerFiles.ReadFile("swagger/" + r.URL.Path[len("/docs/"):])
		contentType = "text/javascript; charset=utf-8"
	case "/docs/openapi/accounts-v1.yaml":
		data, err = contracts.Files.ReadFile("rest/accounts-v1.openapi.yaml")
		contentType = "application/yaml; charset=utf-8"
	case "/docs/openapi/health-v1.yaml":
		data, err = contracts.Files.ReadFile("rest/health-v1.openapi.yaml")
		contentType = "application/yaml; charset=utf-8"
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "documentation unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	_, _ = w.Write(data)
}
