package handlers

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/alextreichler/personal-website/internal/models"
	"github.com/google/uuid"
	"golang.org/x/net/html"
)

// designCSP isolates an uploaded model. "sandbox" without allow-same-origin
// gives it a throwaway origin even when opened directly, so its scripts cannot
// read cookies or call the admin pages. connect-src stops it phoning home.
const designCSP = "sandbox allow-scripts allow-pointer-lock; default-src 'none'; " +
	"script-src 'unsafe-inline' 'unsafe-eval' blob: data: https:; worker-src blob:; " +
	"style-src 'unsafe-inline' https:; img-src data: blob: https:; media-src data: blob: https:; " +
	"font-src data: https:; connect-src data: blob:; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"

// visibleDesign loads a design that this visitor is allowed to see.
func (app *App) visibleDesign(r *http.Request) (*models.Design, bool) {
	d, err := app.DB.GetDesignBySlug(r.PathValue("slug"))
	if err != nil || (d.Status != "published" && !app.isLoggedIn(r)) {
		return nil, false
	}
	return d, true
}

func (app *App) ListDesigns(w http.ResponseWriter, r *http.Request) {
	designs, err := app.DB.GetDesigns(true)
	if err != nil {
		slog.Error("Error fetching models", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	var tiles []tile
	for _, d := range designs {
		tiles = append(tiles, designTile(d))
	}
	app.Render(w, r, "list.html", map[string]interface{}{
		"PageTitle": "Models", "Nav": "models", "Heading": "Models", "Tiles": tiles,
		"MetaDescription": "Interactive models by Alex Treichler.",
		"Empty":           "No models yet.",
	})
}

func (app *App) ViewDesign(w http.ResponseWriter, r *http.Request) {
	d, ok := app.visibleDesign(r)
	if !ok {
		app.NotFound(w, r)
		return
	}
	notes, err := renderMarkdown(d.Notes)
	if err != nil {
		slog.Error("Error rendering model notes", "error", err)
	}
	app.Render(w, r, "model.html", map[string]interface{}{
		"PageTitle": d.Title, "Nav": "models", "Design": d, "NotesHTML": safe(notes),
		"MetaDescription": excerpt(d.Summary, d.Notes, 150), "MetaImage": absolute(r, d.Cover),
	})
}

// DesignFile serves the uploaded HTML itself, for use inside a sandboxed frame.
func (app *App) DesignFile(w http.ResponseWriter, r *http.Request) {
	d, ok := app.visibleDesign(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	b, err := os.ReadFile(filepath.Join(app.Config.DesignPath, filepath.Base(d.File)))
	if err != nil {
		slog.Error("Error reading model file", "slug", d.Slug, "error", err)
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", designCSP)
	h.Del("X-Frame-Options") // frame-ancestors above allows our own pages only
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache") // revalidated by ETag, so replaced files show up at once
	w.Write(b)
}

func (app *App) AdminListDesigns(w http.ResponseWriter, r *http.Request) {
	designs, err := app.DB.GetDesigns(false)
	if err != nil {
		slog.Error("Error fetching models", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	app.Render(w, r, "admin_models.html", map[string]interface{}{"PageTitle": "Models", "Designs": designs})
}

func (app *App) AdminDesignForm(w http.ResponseWriter, r *http.Request) {
	d := &models.Design{Status: "draft"}
	if idStr := r.URL.Query().Get("id"); idStr != "" {
		id, err := strconv.Atoi(idStr)
		if err == nil {
			d, err = app.DB.GetDesignByID(id)
		}
		if err != nil {
			app.NotFound(w, r)
			return
		}
	}
	app.renderDesignForm(w, r, d, "")
}

func (app *App) renderDesignForm(w http.ResponseWriter, r *http.Request, d *models.Design, problem string) {
	data := map[string]interface{}{"PageTitle": "Edit model", "Design": d, "Error": problem, "Saved": r.URL.Query().Get("saved") != ""}
	if d.ID == 0 {
		data["PageTitle"] = "Add a model"
	} else if b, err := os.ReadFile(filepath.Join(app.Config.DesignPath, filepath.Base(d.File))); err == nil {
		data["Missing"] = localReferences(b)
	}
	if problem != "" {
		w.WriteHeader(http.StatusUnprocessableEntity)
	}
	app.Render(w, r, "admin_model_form.html", data)
}

func (app *App) AdminSaveDesign(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	d := &models.Design{CreatedAt: now}
	if idStr := r.FormValue("id"); idStr != "" && idStr != "0" {
		id, err := strconv.Atoi(idStr)
		if err == nil {
			d, err = app.DB.GetDesignByID(id)
		}
		if err != nil {
			app.NotFound(w, r)
			return
		}
	}
	wasDraft := d.Status == "draft"

	d.Title = strings.TrimSpace(r.FormValue("title"))
	d.Summary = strings.TrimSpace(r.FormValue("summary"))
	d.Details = strings.TrimSpace(r.FormValue("details"))
	d.Notes = r.FormValue("notes")
	d.Featured = r.FormValue("featured") == "1"
	d.Status = "draft"
	if r.FormValue("status") == "published" {
		d.Status = "published"
	}
	d.UpdatedAt = now
	if wasDraft && d.Status == "published" {
		d.CreatedAt = now
	}

	fail := func(msg string) { app.renderDesignForm(w, r, d, msg) }
	if d.Title == "" {
		fail("Give the model a title.")
		return
	}
	if d.ID == 0 {
		// The address is fixed after this, so links and embeds keep working.
		base := slugify(d.Title)
		if base == "" {
			base = "model"
		}
		d.Slug = base
		for i := 2; ; i++ {
			if _, err := app.DB.GetDesignBySlug(d.Slug); err != nil {
				break
			}
			d.Slug = fmt.Sprintf("%s-%d", base, i)
		}
	}

	file, err := readUpload(r, "file")
	if err != nil {
		fail("The HTML file could not be read. Try choosing it again.")
		return
	}
	if len(file) == 0 && d.File == "" {
		fail("Choose the model's HTML file.")
		return
	}
	if len(file) > 0 && !looksLikeHTML(file) {
		fail("That file is not an HTML page. Export the model as a single .html file.")
		return
	}
	for field, dst := range map[string]*string{"cover": &d.Cover, "spin": &d.Spin} {
		path, err := app.saveImage(r, field)
		if err != nil {
			fail("Picture not saved: " + err.Error() + ".")
			return
		}
		if path != "" {
			*dst = path
		} else if r.FormValue("remove_"+field) == "1" {
			*dst = ""
		}
	}
	if len(file) > 0 {
		name := uuid.New().String() + ".html"
		if err := os.WriteFile(filepath.Join(app.Config.DesignPath, name), file, 0644); err != nil {
			slog.Error("Error saving model file", "error", err)
			fail("The model could not be saved to disk.")
			return
		}
		d.File = name // earlier versions stay on disk as a backup
	}
	if err := app.DB.SaveDesign(d); err != nil {
		slog.Error("Error saving model", "error", err)
		fail("The model could not be saved.")
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/models/edit?id=%d&saved=1", d.ID), http.StatusSeeOther)
}

func (app *App) AdminDeleteDesign(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.FormValue("id"))
	if err != nil {
		http.Error(w, "Invalid model ID", http.StatusBadRequest)
		return
	}
	if err := app.DB.DeleteDesign(id); err != nil {
		slog.Error("Error deleting model", "error", err)
		http.Error(w, "Error deleting model", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/models", http.StatusSeeOther)
}

func looksLikeHTML(b []byte) bool {
	head := bytes.ToLower(b[:min(len(b), 4096)])
	return strings.HasPrefix(http.DetectContentType(b), "text/") &&
		(bytes.Contains(head, []byte("<!doctype html")) || bytes.Contains(head, []byte("<html")) || bytes.Contains(head, []byte("<script")))
}

// localReferences lists files the page expects to find next to it. Those are
// not uploaded, so the admin form warns about them.
func localReferences(b []byte) []string {
	var out []string
	seen := map[string]bool{}
	z := html.NewTokenizer(bytes.NewReader(b))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return out
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			want := map[string]string{"script": "src", "img": "src", "link": "href", "source": "src", "video": "src", "iframe": "src"}[t.Data]
			for _, a := range t.Attr {
				v := strings.TrimSpace(a.Val)
				l := strings.ToLower(v)
				if want == "" || a.Key != want || v == "" || seen[v] || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "//") ||
					strings.HasPrefix(l, "https:") || strings.HasPrefix(l, "data:") || strings.HasPrefix(l, "blob:") {
					continue
				}
				seen[v] = true
				out = append(out, v)
			}
		}
	}
}
