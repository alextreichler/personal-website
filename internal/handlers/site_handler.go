package handlers

import (
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/alextreichler/personal-website/internal/models"
)

// tile is one panel in a grid of posts and models.
type tile struct {
	URL, Title, Summary, Cover, Meta string
	date                             time.Time
}

func postTile(p *models.Post) tile {
	return tile{"/post/" + p.Slug, p.Title, excerpt(p.Summary, p.Content, 110), p.Cover, kindLabel(p.Kind) + ", " + p.Stage + ", " + p.CreatedAt.Format("January 2006"), p.CreatedAt}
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
	"intro":    "Furniture plans in 3D, a home server cluster, small web tools and whatever else is on my mind.",
	"projects": "Kubernetes visualizer | https://k8svis.neon.toys\nHomelab | https://github.com/alextreichler/homelab\nThis website | https://github.com/alextreichler/personal-website",
	"offcuts":  "",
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
	posts, err := app.DB.GetPublishedPosts(9, 0)
	if err != nil {
		slog.Error("Error fetching posts", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	designs, err := app.DB.GetDesigns(true)
	if err != nil {
		slog.Error("Error fetching models", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	var featured *models.Design
	var tiles []tile
	for _, d := range designs {
		if d.Featured {
			featured = d
			continue
		}
		tiles = append(tiles, designTile(d))
	}
	for _, p := range posts {
		tiles = append(tiles, postTile(p))
	}
	sort.SliceStable(tiles, func(i, j int) bool { return tiles[i].date.After(tiles[j].date) })

	// The newest entry sits beside the featured model, the rest below.
	var lead *tile
	if featured != nil && len(tiles) > 0 {
		lead, tiles = &tiles[0], tiles[1:]
	}

	app.Render(w, r, "home.html", map[string]interface{}{
		"Headline": app.setting("headline"), "Intro": app.setting("intro"),
		"Featured": featured, "Lead": lead, "Tiles": tiles[:min(len(tiles), 9)],
		"Posts": posts[:min(len(posts), 6)], "Designs": designs[:min(len(designs), 6)],
		"Projects": parseLinks(app.setting("projects")), "Offcuts": models.Lines(app.setting("offcuts")),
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
	var tiles []tile
	for _, p := range posts {
		if kind == "" || p.Kind == kind {
			tiles = append(tiles, postTile(p))
		}
	}
	data := map[string]interface{}{
		"PageTitle": "Blog", "Nav": "blog", "Heading": "Blog", "Tiles": tiles, "Kind": kind, "Filter": len(posts) > 0,
		"MetaDescription": "Projects and thoughts by Alex Treichler.",
		"Note":            "Rough is a first pass. Sanded means I have come back to it. Finished means I stand by it.",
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
	app.Render(w, r, "about.html", map[string]interface{}{"PageTitle": "About", "Nav": "about", "AboutHTML": safe(body)})
}
