package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/alextreichler/personal-website/internal/auth"
	"github.com/google/uuid"
	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
)

// renderMarkdown converts Markdown to sanitized HTML.
func renderMarkdown(src string) (string, error) {
	var buf bytes.Buffer
	if err := getMarkdown().Convert([]byte(src), &buf); err != nil {
		return "", err
	}
	p := bluemonday.UGCPolicy()
	p.AllowAttrs("style").OnElements("pre", "code", "span")
	out := p.Sanitize(buf.String())
	out = strings.ReplaceAll(out, "<img ", "<img loading=\"lazy\" ")
	return injectSrcset(out), nil
}

// A model is embedded by putting {{model:its-slug}} on its own line.
var (
	embedHTML = regexp.MustCompile(`<p>\{\{model:([a-z0-9-]+)\}\}</p>`)
	embedText = regexp.MustCompile(`\{\{model:[a-z0-9-]+\}\}`)
	headingRe = regexp.MustCompile(`(?s)<h2 id="([^"]+)">(.*?)</h2>`)
	paraRe    = regexp.MustCompile(`(?s)<p>(.*?)</p>`)
	tagRe     = regexp.MustCompile(`<[^>]*>`)
)

// expandEmbeds replaces embed markers with viewers. It runs on every view, not
// on save, so posts always show the current version of a model.
func (app *App) expandEmbeds(content string, admin bool) string {
	return embedHTML.ReplaceAllStringFunc(content, func(m string) string {
		slug := embedHTML.FindStringSubmatch(m)[1]
		d, err := app.DB.GetDesignBySlug(slug)
		if err != nil || (d.Status != "published" && !admin) {
			if admin {
				return `<p class="notice">No model is called “` + slug + `”. Visitors will not see this line.</p>`
			}
			return ""
		}
		var buf bytes.Buffer
		if err := app.TemplateCache["post.html"].ExecuteTemplate(&buf, "viewer", map[string]any{"Design": d, "Embed": true}); err != nil {
			slog.Error("Error rendering model embed", "slug", slug, "error", err)
			return ""
		}
		return buf.String()
	})
}

type heading struct {
	ID   string
	Text string
}

func tableOfContents(content string) []heading {
	var out []heading
	for _, m := range headingRe.FindAllStringSubmatch(content, -1) {
		out = append(out, heading{ID: m[1], Text: html.UnescapeString(tagRe.ReplaceAllString(m[2], ""))})
	}
	return out
}

// excerpt returns plain text for link previews and the RSS feed.
func excerpt(summary, content string, n int) string {
	if s := strings.TrimSpace(summary); s != "" {
		return s
	}
	rendered, err := renderMarkdown(embedText.ReplaceAllString(content, ""))
	if err != nil {
		return ""
	}
	// Paragraphs only: headings and code read badly as a summary.
	var b strings.Builder
	for _, m := range paraRe.FindAllStringSubmatch(rendered, -1) {
		b.WriteString(tagRe.ReplaceAllString(m[1], "") + " ")
	}
	text := []rune(strings.Join(strings.Fields(html.UnescapeString(b.String())), " "))
	if len(text) <= n {
		return string(text)
	}
	return strings.TrimSpace(string(text[:n])) + "…"
}

func (app *App) isLoggedIn(r *http.Request) bool {
	c, err := r.Cookie(app.Config.SessionCookie)
	if err != nil || c.Value == "" {
		return false
	}
	_, err = auth.Verify(c.Value)
	return err == nil
}

func baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// readUpload returns the bytes of an optional file field, or nil if none was chosen.
func readUpload(r *http.Request, field string) ([]byte, error) {
	f, _, err := r.FormFile(field)
	if errors.Is(err, http.ErrMissingFile) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// saveImage stores an optional uploaded image and returns its public path.
func (app *App) saveImage(r *http.Request, field string) (string, error) {
	b, err := readUpload(r, field)
	if err != nil || len(b) == 0 {
		return "", err
	}
	ext, ok := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp"}[http.DetectContentType(b)]
	if !ok {
		return "", fmt.Errorf("pictures must be JPG, PNG, GIF or WebP")
	}
	name := uuid.New().String() + ext
	if err := os.WriteFile(filepath.Join(app.Config.UploadPath, name), b, 0644); err != nil {
		slog.Error("Error saving image", "error", err)
		return "", fmt.Errorf("the picture could not be saved")
	}
	return "/static/uploads/" + name, nil
}

func safe(s string) template.HTML { return template.HTML(s) }
