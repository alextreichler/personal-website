package handlers

import (
	"fmt"
	"log/slog"
	"net/http"
)

func (app *App) HealthCheck(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func (app *App) RobotsTXT(w http.ResponseWriter, r *http.Request) {
	finalRobots := fmt.Sprintf("User-agent: *\nAllow: /\nDisallow: /admin\nSitemap: %s/sitemap.xml\n", baseURL(r))

	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte(finalRobots))
}

func (app *App) Sitemap(w http.ResponseWriter, r *http.Request) {
	// Fetch all posts for sitemap (limit 10000)
	posts, err := app.DB.GetPublishedPosts(10000, 0)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	base := baseURL(r)

	w.Header().Set("Content-Type", "application/xml")
	w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
	<url>
		<loc>` + base + `/</loc>
		<changefreq>daily</changefreq>
		<priority>1.0</priority>
	</url>
	<url>
		<loc>` + base + `/about</loc>
		<changefreq>monthly</changefreq>
		<priority>0.8</priority>
	</url>
`))

	designs, err := app.DB.GetDesigns(true)
	if err != nil {
		slog.Error("Error fetching models for sitemap", "error", err)
	}
	for _, d := range designs {
		fmt.Fprintf(w, "	<url>\n		<loc>%s/models/%s</loc>\n		<lastmod>%s</lastmod>\n	</url>\n", base, d.Slug, d.UpdatedAt.Format("2006-01-02"))
	}

	for _, post := range posts {
		url := fmt.Sprintf("%s/post/%s", base, post.Slug)
		date := post.UpdatedAt.Format("2006-01-02")
		w.Write([]byte(fmt.Sprintf(`	<url>
		<loc>%s</loc>
		<lastmod>%s</lastmod>
		<changefreq>weekly</changefreq>
		<priority>0.9</priority>
	</url>
`, url, date)))
	}

	w.Write([]byte(`</urlset>`))
}
