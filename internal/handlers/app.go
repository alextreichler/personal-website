package handlers

import (
	"crypto/sha256"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/alextreichler/personal-website/internal/auth"
	"github.com/alextreichler/personal-website/internal/config"
	"github.com/alextreichler/personal-website/internal/middleware"
	"github.com/alextreichler/personal-website/internal/repository"
)

type App struct {
	DB            *repository.Database
	TemplateCache map[string]*template.Template
	Config        *config.Config
}

func NewApp(db *repository.Database, cfg *config.Config) *App {
	// Pre-compile templates into a cache
	cache := make(map[string]*template.Template)

	funcs := template.FuncMap{"asset": assetURLs(cfg.StaticPath), "excerpt": excerpt}

	pages := []string{
		"home.html",
		"login.html",
		"dashboard.html",
		"admin_posts.html",
		"admin_post_form.html",
		"admin_models.html",
		"admin_model_form.html",
		"list.html",
		"model.html",
		"about.html",
		"admin_about.html",
		"admin_media.html",
		"post.html",
		"error.html",
		// Add other templates here as they are created
	}

	for _, page := range pages {
		name := page

		// Corrected: Ensure paths are explicit relative to the project root.
		// The error suggests "web/template/" might be prefixed again internally.
		// By providing the full relative paths directly, we avoid filepath.Join's
		// potential for unexpected behavior with ParseFiles in this context.
		// TODO: Use cfg.StaticPath logic if templates move, but they are in template/ not static/
		ts, err := template.New("base.html").Funcs(funcs).ParseFiles("web/template/base.html", "web/template/partials.html", "web/template/"+page)
		if err != nil {
			slog.Error("Error parsing template", "name", name, "error", err)
			os.Exit(1)
		}

		cache[name] = ts
	}

	return &App{
		DB:            db,
		TemplateCache: cache,
		Config:        cfg,
	}
}

// assetURLs returns a template function that adds a content hash to static file
// links. They are cached for a year, so a changed file needs a new address.
func assetURLs(dir string) func(string) string {
	var mu sync.Mutex
	cache := map[string]string{}
	return func(name string) string {
		mu.Lock()
		defer mu.Unlock()
		if u, ok := cache[name]; ok {
			return u
		}
		u := "/static/" + name
		if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			u += fmt.Sprintf("?v=%x", sha256.Sum256(b))[:13]
		}
		cache[name] = u
		return u
	}
}

func (app *App) Render(w http.ResponseWriter, r *http.Request, name string, data interface{}) {
	ts, ok := app.TemplateCache[name]
	if !ok {
		http.Error(w, "Template not found", http.StatusInternalServerError)
		slog.Error("Template not found in cache", "name", name)
		return
	}

	// Inject default data like CurrentYear if data is a map
	if dataMap, ok := data.(map[string]interface{}); ok {
		if _, exists := dataMap["CurrentYear"]; !exists {
			dataMap["CurrentYear"] = time.Now().Year()
		}

		// Inject login status
		cookie, err := r.Cookie(app.Config.SessionCookie)
		if err == nil && cookie.Value != "" {
			username, err := auth.Verify(cookie.Value)
			if err == nil {
				dataMap["IsLoggedIn"] = true
				dataMap["Username"] = username
			} else {
				dataMap["IsLoggedIn"] = false
				dataMap["Username"] = ""
			}
		} else {
			dataMap["IsLoggedIn"] = false
			dataMap["Username"] = ""
		}

		// Inject CSRF token
		dataMap["CSRFToken"] = middleware.GetCSRFToken(r)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	// Execute "base.html" which is the layout
	err := ts.ExecuteTemplate(w, "base.html", data)
	if err != nil {
		slog.Error("Error rendering template", "name", name, "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

func (app *App) RenderError(w http.ResponseWriter, r *http.Request, status int, message string) {
	w.WriteHeader(status)
	data := map[string]interface{}{
		"StatusCode": status,
		"Message":    message,
		"PageTitle":  "Error",
	}
	app.Render(w, r, "error.html", data)
}

func (app *App) NotFound(w http.ResponseWriter, r *http.Request) {
	app.RenderError(w, r, http.StatusNotFound, "Page Not Found")
}
