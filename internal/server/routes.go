package server

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"path"
	"strconv"
	"strings"

	"timterests/cmd/web"
	"timterests/internal/auth"
	apperrors "timterests/internal/errors"
)

// Cache lifetimes. Filenames are not content-hashed, so changes only
// propagate once the window lapses.
//
// Images and fonts are the heavy assets and rarely change, so they get a long
// window. CSS and JS are edited often, so they get barely any. Public pages are
// held at the edge only and the browser always revalidates. Admin routes and the
// sign-in flow are never stored, because the edge cache does not key on cookies
// and would hand one visitor's page to the next.
const (
	longCacheControl    = "public, max-age=604800"
	defaultCacheControl = "public, max-age=60"
	pageCacheControl    = "public, max-age=0, s-maxage=60"
	noStoreCacheControl = "no-store"
)

const originSecretHeader = "X-Origin-Secret"

// RegisterRoutes configures all HTTP routes and returns the handler.
func (s *Server) RegisterRoutes() http.Handler {
	mux := http.NewServeMux()

	// Favicon Route
	mux.Handle("/favicon.ico", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, web.Files, "assets/favicon.ico")
	}))

	// Image Routes
	mux.Handle("/storage/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.ImageHandler(w, r, *s.Storage)
	}))

	// Serve static files from the "web" directory
	mux.Handle("/assets/", http.FileServer(http.FS(web.Files)))

	// Home Routes
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.HomeHandler(w, r, *s.Storage)
	}))
	mux.Handle("/home", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.HomeHandler(w, r, *s.Storage)
	}))
	mux.Handle("/web", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.HomeHandler(w, r, *s.Storage)
	}))
	mux.Handle("/web/home", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.HomeHandler(w, r, *s.Storage)
	}))

	mux.Handle("/admin", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		web.AdminPageHandler(w, r, s.auth)
	}))

	mux.Handle("/admin/documents", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		web.AdminDocumentsPageHandler(w, r, *s.Storage, s.auth)
	}))

	mux.Handle("/admin/documents/table", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		web.AdminDocumentsTableHandler(w, r, *s.Storage, s.auth)
	}))

	mux.Handle("/admin/documents/delete", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		web.DeleteDocumentHandler(w, r, *s.Storage, s.auth)
	}))

	mux.Handle("/admin/upload", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			web.UploadDocumentHandler(w, r, *s.Storage, s.auth)

			return
		}

		web.UploadPageHandler(w, r, s.auth)
	}))

	mux.Handle("/writer", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		var (
			docType, key string
			typeID       int
		)

		err := r.ParseForm()
		if err != nil {
			web.HandleError(w, r, apperrors.ParseFormFailed(err), "writer", "parseForm")

			return
		}

		docType = r.FormValue("document-type")
		if docType == "" {
			docType = "articles" // default
		}

		typeIDString := r.FormValue("type-id")
		if typeIDString != "" {
			var err error

			typeID, err = strconv.Atoi(typeIDString)
			if err != nil {
				web.HandleError(w, r, apperrors.BadRequest(err), "writer", "parseTypeID")

				return
			}
		}

		key = r.FormValue("document-key")

		web.WriterPageHandler(w, r, *s.Storage, docType, key, typeID, s.auth)
	}))

	mux.Handle("/writer/form", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		web.WriterFormHandler(w, r, r.URL.Query().Get("document-type"), s.auth)
	}))

	mux.Handle("/write", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		web.WriteDocumentHandler(w, r, *s.Storage, s.auth)
	}))

	mux.Handle("/download", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		documentKey := r.URL.Query().Get("key")
		web.DownloadDocumentHandler(w, r, *s.Storage, documentKey, s.auth)
	}))

	mux.Handle("/download/new", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		web.DownloadNewDocumentHandler(w, r, s.auth)
	}))

	// SEO
	mux.HandleFunc("/robots.txt", web.RobotsHandler)
	mux.Handle("/sitemap.xml", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.SitemapHandler(w, r, *s.Storage)
	}))
	mux.Handle("/rss.xml", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.RSSHandler(w, r, *s.Storage)
	}))

	// Health check
	mux.HandleFunc("/health", s.HealthHandler)

	// About Routes
	mux.Handle("/about", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.AboutHandler(w, r, *s.Storage)
	}))
	mux.Handle("/about/tab", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.AboutTabHandler(w, r, *s.Storage, r.URL.Query().Get("tab"))
	}))

	// Login Routes
	mux.Handle("/login", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.LoginHandler(w, r)
	}))
	mux.Handle("/auth/login", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.OIDCLoginHandler(w, r, s.oidc)
	}))
	mux.Handle("/auth/callback", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.OIDCCallbackHandler(w, r, s.oidc)
	}))
	mux.Handle("/logout", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.LogoutHandler(w, r, s.auth, s.oidc)
	}))

	// Article Routes
	mux.Handle("/articles", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		design := r.URL.Query().Get("design")
		tag := r.URL.Query().Get("tag")
		web.ArticlesPageHandler(w, r, *s.Storage, tag, design)
	}))
	mux.Handle("/articles/list", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		design := r.URL.Query().Get("design")
		tag := r.URL.Query().Get("tag")
		web.ArticlesListHandler(w, r, *s.Storage, tag, design)
	}))
	mux.Handle("/articles/{slug}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.GetArticleHandler(w, r, *s.Storage, r.PathValue("slug"))
	}))
	mux.Handle("/article", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.LegacyArticleRedirect(w, r, *s.Storage, r.URL.Query().Get("id"))
	}))
	// Projects Routes
	mux.Handle("/projects", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		design := r.URL.Query().Get("design")
		tag := r.URL.Query().Get("tag")
		web.ProjectsPageHandler(w, r, *s.Storage, tag, design)
	}))
	mux.Handle("/projects/list", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		design := r.URL.Query().Get("design")
		tag := r.URL.Query().Get("tag")
		web.ProjectsListHandler(w, r, *s.Storage, tag, design)
	}))
	mux.Handle("/projects/{slug}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.GetProjectHandler(w, r, *s.Storage, r.PathValue("slug"))
	}))
	mux.Handle("/project", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.LegacyProjectRedirect(w, r, *s.Storage, r.URL.Query().Get("id"))
	}))
	// Reading List Routes
	mux.Handle("/reading-list", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		design := r.URL.Query().Get("design")
		tag := r.URL.Query().Get("tag")
		web.ReadingListPageHandler(w, r, *s.Storage, tag, design)
	}))
	mux.Handle("/reading-list/list", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		design := r.URL.Query().Get("design")
		tag := r.URL.Query().Get("tag")
		web.ReadingListListHandler(w, r, *s.Storage, tag, design)
	}))
	mux.Handle("/reading-list/{slug}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.GetReadingListBook(w, r, *s.Storage, r.PathValue("slug"))
	}))
	mux.Handle("/book", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		web.LegacyBookRedirect(w, r, *s.Storage, r.URL.Query().Get("id"))
	}))
	// Letter Routes
	// Letters are private, so both routes are gated like the admin pages.
	mux.Handle("/letters", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		design := r.URL.Query().Get("design")
		tag := r.URL.Query().Get("tag")
		web.LettersPageHandler(w, r, *s.Storage, tag, design, s.auth)
	}))
	mux.Handle("/letters/list", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		design := r.URL.Query().Get("design")
		tag := r.URL.Query().Get("tag")
		web.LettersListHandler(w, r, *s.Storage, tag, design, s.auth)
	}))
	mux.Handle("/letters/{slug}", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		web.GetLetterHandler(w, r, *s.Storage, r.PathValue("slug"), s.auth)
	}))
	mux.Handle("/letter", s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		web.LegacyLetterRedirect(w, r, *s.Storage, r.URL.Query().Get("id"), s.auth)
	}))
	// Wrap: recovery is outermost so it catches panics from all inner middleware.
	return recoveryMiddleware(
		securityHeadersMiddleware(s.originSecretMiddleware(
			s.corsMiddleware(s.maxBytesMiddleware(s.authContextMiddleware(cacheControlMiddleware(mux)))),
		)),
	)
}

// requireAuth redirects unauthenticated requests to the login page. Applied at
// registration so a new admin route is covered by wrapping it rather than by
// remembering a guard clause; handlers keep their own checks for direct calls.
func (s *Server) requireAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", noStoreCacheControl)

		if !auth.IsAdmin(r.Context()) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)

			return
		}

		next(w, r)
	})
}

// authContextMiddleware resolves the request's auth state once and stores it in
// the context. Verifying the signed session cookie is not free, and templates
// need the answer as well as handlers, so doing it here avoids repeating the
// work for every component that asks.
func (s *Server) authContextMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := auth.WithAuthenticated(r.Context(), s.auth.IsAuthenticated(r))

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				err := apperrors.PanicRecovered(fmt.Errorf("panic: %v", rec))
				web.HandleError(w, r, err, r.URL.Path, r.Method)
			}
		}()

		next.ServeHTTP(w, r)
	})
}

// maxBytesMiddleware limits the request body to 10MB on all routes to prevent
// memory exhaustion from oversized form submissions or request bodies.
func (s *Server) maxBytesMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
		next.ServeHTTP(w, r)
	})
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set(
			"Permissions-Policy",
			"camera=(), microphone=(), geolocation=()",
		)

		next.ServeHTTP(w, r)
	})
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Set CORS headers
		w.Header().Set("Access-Control-Allow-Origin", web.Site().URL)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, PATCH")
		w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-CSRF-Token")

		// Handle preflight OPTIONS requests
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)

			return
		}

		// Proceed with the next handler
		next.ServeHTTP(w, r)
	})
}

// originSecretMiddleware rejects requests without CloudFront's secret header, except /health.
func (s *Server) originSecretMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.originSecret == "" || r.URL.Path == "/health" {
			next.ServeHTTP(w, r)

			return
		}

		got := r.Header.Get(originSecretHeader)
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.originSecret)) != 1 {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)

			return
		}

		next.ServeHTTP(w, r)
	})
}

// cacheControlMiddleware sets a default Cache-Control that handlers may override.
func cacheControlMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", cacheControlFor(r.URL.Path))
		next.ServeHTTP(w, r)
	})
}

// cacheControlFor picks the Cache-Control value for a request path.
func cacheControlFor(urlPath string) string {
	if isAssetPath(urlPath) {
		return assetCacheControl(urlPath)
	}

	if isUncachedPath(urlPath) {
		return noStoreCacheControl
	}

	return pageCacheControl
}

// assetCacheControl gives images and fonts the long lifetime and other assets the short one.
func assetCacheControl(urlPath string) string {
	switch strings.ToLower(path.Ext(urlPath)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".ico", ".woff", ".woff2":
		return longCacheControl
	default:
		return defaultCacheControl
	}
}

// isAssetPath reports whether urlPath serves a static asset or a public image.
func isAssetPath(urlPath string) bool {
	return strings.HasPrefix(urlPath, "/assets/") || strings.HasPrefix(urlPath, "/storage/") ||
		urlPath == "/favicon.ico"
}

// isUncachedPath reports whether urlPath is the sign-in flow or the health check.
func isUncachedPath(urlPath string) bool {
	return strings.HasPrefix(urlPath, "/auth/") || urlPath == "/login" || urlPath == "/logout" ||
		urlPath == "/health"
}

// HelloWorldHandler responds with a simple "Hello World" message ensuring server is running.
func (s *Server) HelloWorldHandler(w http.ResponseWriter, _ *http.Request) {
	resp := map[string]string{"message": "Hello World"}

	jsonResp, err := json.Marshal(resp)
	if err != nil {
		http.Error(w, "Failed to marshal response", http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")

	_, err = w.Write(jsonResp)
	if err != nil {
		log.Printf("Failed to write response: %v", err)
	}
}

// HealthHandler responds with the current health status of the application.
func (s *Server) HealthHandler(w http.ResponseWriter, _ *http.Request) {
	result := s.Storage.Health()

	resp, err := json.Marshal(result)
	if err != nil {
		http.Error(w, "Failed to marshal health check response", http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")

	if !result.Healthy() {
		w.WriteHeader(http.StatusServiceUnavailable)
	}

	_, err = w.Write(resp)
	if err != nil {
		log.Printf("Failed to write response: %v", err)
	}
}
