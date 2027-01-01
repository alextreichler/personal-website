package main

import (
	"net/http"

	"github.com/alextreichler/personal-website/internal/handlers"
	"github.com/alextreichler/personal-website/internal/middleware"
	"golang.org/x/time/rate"
)

func routes(app *handlers.App) http.Handler {
	mux := http.NewServeMux()

	// Rate Limiter: 5 requests per second, burst of 10
	limiter := middleware.NewRateLimiter(rate.Limit(5), 10)

	mux.HandleFunc("GET /", app.Home)
	mux.HandleFunc("GET /admin", limiter.Limit(http.HandlerFunc(app.Login)).ServeHTTP)
	mux.HandleFunc("POST /admin", limiter.Limit(http.HandlerFunc(app.LoginPost)).ServeHTTP)
	mux.HandleFunc("GET /logout", app.Logout)
	mux.HandleFunc("GET /post/", app.ViewPost)
	mux.HandleFunc("GET /rss.xml", app.RSSFeed)
	mux.HandleFunc("GET /sitemap.xml", app.Sitemap)
	mux.Handle("GET /metrics", middleware.InternalOnly(middleware.MetricsHandler()))
	mux.HandleFunc("GET /robots.txt", app.RobotsTXT)
	mux.HandleFunc("GET /blog", app.Blog)
	mux.Handle("GET /thoughts", http.RedirectHandler("/blog", http.StatusMovedPermanently))
	mux.HandleFunc("GET /about", app.About)
	mux.HandleFunc("GET /models", app.ListDesigns)
	mux.HandleFunc("GET /models/{slug}", app.ViewDesign)
	mux.HandleFunc("GET /models/{slug}/file", app.DesignFile)

	// Health Check for Kubernetes
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	// Protected Admin Routes
	isProd := app.Config.Env == "production"
	mux.HandleFunc("GET /admin/dashboard", middleware.AuthMiddleware(isProd, app.AdminDashboard))
	mux.HandleFunc("GET /admin/posts", middleware.AuthMiddleware(isProd, app.AdminListPosts))
	mux.HandleFunc("GET /admin/posts/new", middleware.AuthMiddleware(isProd, app.AdminNewPost))
	mux.HandleFunc("POST /admin/posts/new", middleware.AuthMiddleware(isProd, app.AdminCreatePost))
	mux.HandleFunc("GET /admin/posts/edit", middleware.AuthMiddleware(isProd, app.AdminEditPost))
	mux.HandleFunc("POST /admin/posts/edit", middleware.AuthMiddleware(isProd, app.AdminUpdatePost))
	mux.HandleFunc("POST /admin/posts/delete", middleware.AuthMiddleware(isProd, app.AdminDeletePost))

	mux.HandleFunc("GET /admin/posts/preview", middleware.AuthMiddleware(isProd, app.AdminPreviewPost))

	mux.HandleFunc("GET /admin/models", middleware.AuthMiddleware(isProd, app.AdminListDesigns))
	mux.HandleFunc("GET /admin/models/new", middleware.AuthMiddleware(isProd, app.AdminDesignForm))
	mux.HandleFunc("GET /admin/models/edit", middleware.AuthMiddleware(isProd, app.AdminDesignForm))
	mux.HandleFunc("POST /admin/models/save", middleware.AuthMiddleware(isProd, app.AdminSaveDesign))
	mux.HandleFunc("POST /admin/models/delete", middleware.AuthMiddleware(isProd, app.AdminDeleteDesign))

	mux.HandleFunc("GET /admin/about", middleware.AuthMiddleware(isProd, app.AdminEditAbout))
	mux.HandleFunc("POST /admin/about", middleware.AuthMiddleware(isProd, app.AdminUpdateAbout))

	mux.HandleFunc("GET /admin/media", middleware.AuthMiddleware(isProd, app.AdminMediaManager))
	mux.HandleFunc("POST /admin/media/upload", middleware.AuthMiddleware(isProd, app.AdminUploadImage))

	// Static File Server with Cache Headers
	fileServer := http.StripPrefix("/static/", http.FileServer(http.Dir(app.Config.StaticPath)))
	mux.Handle("GET /static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Cache static files for 1 year (immutable)
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		fileServer.ServeHTTP(w, r)
	}))

	// Apply Middleware Chain
	// Flow: Request -> Metrics -> Gzip -> Security -> CSRF -> ETag -> Mux
	return middleware.BodyLimitMiddleware(middleware.MetricsMiddleware(
		middleware.GzipMiddleware(
			middleware.SecurityHeadersMiddleware(
				middleware.CSRFMiddleware(isProd)(
					middleware.ETagMiddleware(mux),
				),
			),
		),
	))
}
