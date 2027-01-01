package handlers

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/alextreichler/personal-website/internal/models"
)

// tile is one panel in the grid of models.
type tile struct {
	URL, Title, Summary, Cover, Meta string
	date                             time.Time
}

func kindLabel(kind string) string {
	if kind == "project" {
		return "Project"
	}
	return "Thought"
}

func designTile(d *models.Design) tile {
	return tile{"/models/" + d.Slug, d.Title, d.Summary, d.Cover, "Model, " + d.UpdatedAt.Format("January 2006"), d.CreatedAt}
}

func absolute(r *http.Request, path string) string {
	if path == "" {
		return ""
	}
	return baseURL(r) + path
}

// Text on the home page, editable at /admin/about.
var settingDefaults = map[string]string{
	"headline": "I make things, then write down what I learned",
	"intro":    "Projects, 3D models, a home server and whatever else is on my mind.",
	"projects": "Kubernetes visualizer | https://k8svis.neon.toys\nHomelab | https://github.com/alextreichler/homelab\nThis website | https://github.com/alextreichler/personal-website",
}

func (app *App) setting(key string) string {
	if v, err := app.DB.GetSetting(key); err == nil {
		return v
	}
	return settingDefaults[key]
}

type link struct{ Name, URL string }

func parseLinks(s string) []link {
	var out []link
	for _, l := range models.Lines(s) {
		name, url, ok := strings.Cut(l, "|")
		url = strings.TrimSpace(url)
		if ok && (strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "/")) {
			out = append(out, link{strings.TrimSpace(name), url})
		}
	}
	return out
}

func (app *App) Home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		app.NotFound(w, r)
		return
	}
	const shown = 20
	posts, err := app.DB.GetPublishedPosts(shown+1, 0) // one extra tells us whether there are more
	if err != nil {
		slog.Error("Error fetching posts", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	app.Render(w, r, "home.html", map[string]interface{}{
		"Nav": "home", "Headline": app.setting("headline"), "Intro": app.setting("intro"),
		"Posts": posts[:min(len(posts), shown)], "More": len(posts) > shown, "Empty": "Nothing published yet.",
		"MetaDescription": app.setting("intro"),
	})
}

// Blog lists every post, or only one kind with ?kind=project or ?kind=thought.
func (app *App) Blog(w http.ResponseWriter, r *http.Request) {
	posts, err := app.DB.GetPublishedPosts(1000, 0)
	if err != nil {
		slog.Error("Error fetching posts", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	kind := r.URL.Query().Get("kind")
	if kind != "project" && kind != "thought" {
		kind = ""
	}
	shown := posts[:0:0]
	for _, p := range posts {
		if kind == "" || p.Kind == kind {
			shown = append(shown, p)
		}
	}
	data := map[string]interface{}{
		"PageTitle": "Blog", "Nav": "blog", "Heading": "Blog", "Posts": shown, "Kind": kind, "Filter": true,
		"MetaDescription": "Projects and thoughts by Alex Treichler.",
		"Empty":           "Nothing published yet.",
	}
	if kind != "" {
		data["Empty"] = "No " + kind + "s published yet."
	}
	app.Render(w, r, "list.html", data)
}

func (app *App) About(w http.ResponseWriter, r *http.Request) {
	body, err := renderMarkdown(app.setting("about"))
	if err != nil {
		slog.Error("Error rendering about page", "error", err)
	}
	app.Render(w, r, "about.html", map[string]interface{}{"PageTitle": "About", "Nav": "about", "AboutHTML": safe(body), "Projects": parseLinks(app.setting("projects"))})
}
