package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv" // Added this import
	"strings"
	"time"

	"github.com/alextreichler/personal-website/internal/models"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/parser"
	"golang.org/x/net/html"
)

// Helper to get a configured Goldmark instance
func getMarkdown() goldmark.Markdown {
	return goldmark.New(
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithExtensions(
			highlighting.NewHighlighting(
				highlighting.WithStyle("dracula"),
			),
		),
	)
}

func (app *App) ViewPost(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimPrefix(r.URL.Path, "/post/")

	post, err := app.DB.GetPostBySlug(slug)
	if err != nil {
		app.NotFound(w, r)
		return
	}
	app.renderPost(w, r, post)
}

// AdminPreviewPost shows a saved post, including drafts, as visitors would see it.
func (app *App) AdminPreviewPost(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil {
		app.NotFound(w, r)
		return
	}
	post, err := app.DB.GetPostByID(id)
	if err != nil {
		app.NotFound(w, r)
		return
	}
	app.renderPost(w, r, post)
}

func (app *App) renderPost(w http.ResponseWriter, r *http.Request, post *models.Post) {
	content := post.HTMLContent
	if content == "" {
		var err error
		if content, err = renderMarkdown(post.Content); err != nil {
			slog.Error("Error rendering markdown", "error", err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
	}

	app.Render(w, r, "post.html", map[string]interface{}{
		"Post":            post,
		"Nav":             "blog",
		"Contents":        tableOfContents(content),
		"ContentHTML":     safe(app.expandEmbeds(content, app.isLoggedIn(r))),
		"PageTitle":       post.Title,
		"MetaDescription": excerpt(post.Summary, post.Content, 150),
		"MetaImage":       absolute(r, post.Cover),
	})
}

func (app *App) AdminListPosts(w http.ResponseWriter, r *http.Request) {
	posts, err := app.DB.GetAllPosts()
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	data := map[string]interface{}{
		"Posts": posts,
	}

	app.Render(w, r, "admin_posts.html", data)
}

func (app *App) AdminNewPost(w http.ResponseWriter, r *http.Request) {
	app.renderPostForm(w, r, &models.Post{Status: "draft", Kind: "thought", Stage: "early"})
}

func (app *App) AdminCreatePost(w http.ResponseWriter, r *http.Request) {
	err := r.ParseMultipartForm(8 << 20)
	if err != nil && !errors.Is(err, http.ErrNotMultipart) {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	title := r.FormValue("title")
	content := r.FormValue("content")
	slug := r.FormValue("slug")
	status := r.FormValue("status")
	tagsInput := r.FormValue("tags")

	// --- Input Validation ---
	if strings.TrimSpace(title) == "" {
		http.Error(w, "Title cannot be empty", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(content) == "" {
		http.Error(w, "Content cannot be empty", http.StatusBadRequest)
		return
	}
	if status != "draft" && status != "published" {
		status = "draft" // Default to draft if invalid status provided
	}

	// Simple slug generation if empty
	if slug == "" {
		slug = slugify(title)
	} else {
		slug = slugify(slug) // Ensure user-provided slug is also slugified
	}
	// --- End Input Validation ---

	now := time.Now()
	post := &models.Post{
		Title:     title,
		Slug:      slug,
		Content:   content,
		Status:    status,
		CreatedAt: now,
		UpdatedAt: now,
		Views:     0,
	}

	if post.HTMLContent, err = renderMarkdown(content); err != nil {
		slog.Error("Error rendering markdown", "error", err)
	}
	if err := app.applyPostExtras(r, post); err != nil {
		http.Error(w, "Picture not saved: "+err.Error()+". Go back to keep editing.", http.StatusUnprocessableEntity)
		return
	}

	if err := app.DB.CreatePost(post); err != nil {
		slog.Error("Error creating post", "error", err)
		http.Error(w, "Error creating post", http.StatusInternalServerError)
		return
	}

	if err := app.DB.SetPostTags(post.ID, strings.Split(tagsInput, ",")); err != nil {
		slog.Error("Error saving tags", "error", err)
	}

	http.Redirect(w, r, fmt.Sprintf("/admin/posts/edit?id=%d&saved=1", post.ID), http.StatusSeeOther)
}

func slugify(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "-") // Replace spaces with hyphens
	s = strings.Map(func(r rune) rune { // Remove non-alphanumeric characters
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return -1
	}, s)
	s = strings.Trim(s, "-") // Trim leading/trailing hyphens
	// Replace multiple hyphens with a single hyphen
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return s
}

// injectSrcset parses the HTML and adds srcset attributes to our optimized images
func injectSrcset(htmlContent string) string {
	doc, err := html.Parse(strings.NewReader(htmlContent))
	if err != nil {
		return htmlContent // Fallback to original if parsing fails
	}

	var f func(*html.Node)
	f = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "img" {
			var src string
			for _, a := range n.Attr {
				if a.Key == "src" {
					src = a.Val
					break
				}
			}

			// Check if this is one of our optimized images
			// Expected format: .../optimized/optimized_UUID.webp
			if strings.Contains(src, "/optimized/optimized_") && strings.HasSuffix(src, ".webp") {
				base := strings.TrimSuffix(src, ".webp")

				// Construct srcset
				// We have: base.webp (1200w), base_800w.webp, base_400w.webp
				srcset := fmt.Sprintf("%s_400w.webp 400w, %s_800w.webp 800w, %s.webp 1200w", base, base, base)

				// Add srcset attribute
				n.Attr = append(n.Attr, html.Attribute{Key: "srcset", Val: srcset})

				// Add sizes attribute
				sizes := "(max-width: 600px) 400px, (max-width: 900px) 800px, 1200px"
				n.Attr = append(n.Attr, html.Attribute{Key: "sizes", Val: sizes})
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
	}
	f(doc)

	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return htmlContent
	}

	// html.Render wraps content in <html><head></head><body>...</body></html> if it's a full doc,
	// or just nodes. Since we parsed a fragment (likely), html.Parse might add html/body tags.
	// Let's check. html.Parse usually expects a full doc.
	// For fragments, we should traverse the body's children.
	// However, simple hack: render and strip the tags if they were added, or just return the body content.
	// Actually, for post content, it's a fragment. html.Parse will put it in <html><body>...

	// Correct approach for fragment:
	// Find <body> and render its children
	var body *html.Node
	var findBody func(*html.Node)
	findBody = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "body" {
			body = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findBody(c)
		}
	}
	findBody(doc)

	if body != nil {
		var bodyBuf bytes.Buffer
		for c := body.FirstChild; c != nil; c = c.NextSibling {
			html.Render(&bodyBuf, c)
		}
		return bodyBuf.String()
	}

	return buf.String()
}

func (app *App) AdminEditPost(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid post ID", http.StatusBadRequest)
		return
	}

	post, err := app.DB.GetPostByID(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	app.renderPostForm(w, r, post)
}

func (app *App) renderPostForm(w http.ResponseWriter, r *http.Request, post *models.Post) {
	designs, err := app.DB.GetDesigns(false)
	if err != nil {
		slog.Error("Error fetching models", "error", err)
	}
	title := "Edit post"
	if post.ID == 0 {
		title = "New post"
	}
	app.Render(w, r, "admin_post_form.html", map[string]interface{}{
		"PageTitle": title, "Post": post, "TagsString": strings.Join(post.Tags, ", "),
		"Designs": designs, "Saved": r.URL.Query().Get("saved") != "",
	})
}

// applyPostExtras copies the summary, kind, stage and cover picture from the form.
func (app *App) applyPostExtras(r *http.Request, post *models.Post) error {
	post.Summary = strings.TrimSpace(r.FormValue("summary"))
	post.Kind = "thought"
	if r.FormValue("kind") == "project" {
		post.Kind = "project"
	}
	post.Stage = "early"
	if s := r.FormValue("stage"); s == "in progress" || s == "finished" {
		post.Stage = s
	}
	cover, err := app.saveImage(r, "cover")
	if err != nil {
		return err
	}
	if cover != "" {
		post.Cover = cover
	} else if r.FormValue("remove_cover") == "1" {
		post.Cover = ""
	}
	return nil
}

func (app *App) AdminUpdatePost(w http.ResponseWriter, r *http.Request) {
	err := r.ParseMultipartForm(8 << 20)
	if err != nil && !errors.Is(err, http.ErrNotMultipart) {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	idStr := r.FormValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid post ID", http.StatusBadRequest)
		return
	}

	post, err := app.DB.GetPostByID(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// --- Input Validation ---
	title := r.FormValue("title")
	content := r.FormValue("content")
	slug := r.FormValue("slug")
	status := r.FormValue("status")
	tagsInput := r.FormValue("tags")

	if strings.TrimSpace(title) == "" {
		http.Error(w, "Title cannot be empty", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(content) == "" {
		http.Error(w, "Content cannot be empty", http.StatusBadRequest)
		return
	}
	if status != "draft" && status != "published" {
		status = "draft" // Default to draft if invalid status provided
	}

	now := time.Now()

	// Update CreatedAt if publishing a draft
	if post.Status == "draft" && status == "published" {
		post.CreatedAt = now
	}

	post.Title = title
	post.Content = content
	post.Status = status

	if slug == "" {
		post.Slug = slugify(post.Title)
	} else {
		post.Slug = slugify(slug) // Ensure user-provided slug is also slugified
	}
	post.UpdatedAt = now

	if post.HTMLContent, err = renderMarkdown(content); err != nil {
		slog.Error("Error rendering markdown", "error", err)
	}
	if err := app.applyPostExtras(r, post); err != nil {
		http.Error(w, "Picture not saved: "+err.Error()+". Go back to keep editing.", http.StatusUnprocessableEntity)
		return
	}

	// --- End Input Validation ---

	err = app.DB.UpdatePost(post)
	if err != nil {
		slog.Error("Error updating post", "error", err)
		http.Error(w, "Error updating post", http.StatusInternalServerError)
		return
	}

	// Update Tags
	tags := strings.Split(tagsInput, ",")
	if err := app.DB.SetPostTags(post.ID, tags); err != nil {
		slog.Error("Error updating tags", "error", err)
	}

	http.Redirect(w, r, fmt.Sprintf("/admin/posts/edit?id=%d&saved=1", post.ID), http.StatusSeeOther)
}

func (app *App) AdminDeletePost(w http.ResponseWriter, r *http.Request) {
	err := r.ParseForm()
	if err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	idStr := r.FormValue("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid post ID", http.StatusBadRequest)
		return
	}

	err = app.DB.DeletePost(id)
	if err != nil {
		slog.Error("Error deleting post", "error", err)
		http.Error(w, "Error deleting post", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/admin/posts", http.StatusSeeOther)
}
