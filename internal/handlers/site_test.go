package handlers

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alextreichler/personal-website/internal/auth"
	"github.com/alextreichler/personal-website/internal/config"
	"github.com/alextreichler/personal-website/internal/repository"
)

func testApp(t *testing.T) *App {
	t.Helper()
	t.Chdir("../..") // templates load relative to the project root
	dir := t.TempDir()
	db, err := repository.NewDatabase(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Conn.Close() })
	for range 2 { // migrations must be safe to repeat
		if err := db.Migrate(); err != nil {
			t.Fatal(err)
		}
	}
	auth.SecretKey = []byte("test")
	return NewApp(db, &config.Config{StaticPath: "web/static", UploadPath: dir, DesignPath: dir, SessionCookie: "admin_session"})
}

func post(t *testing.T, h http.HandlerFunc, fields, files map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	for k, v := range fields {
		m.WriteField(k, v)
	}
	for k, v := range files {
		f, _ := m.CreateFormFile(k, k)
		f.Write([]byte(v))
	}
	m.Close()
	r := httptest.NewRequest("POST", "/", &b)
	r.Header.Set("Content-Type", m.FormDataContentType())
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func get(h http.HandlerFunc, path, slug string, admin bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	r.SetPathValue("slug", slug)
	if admin {
		r.AddCookie(&http.Cookie{Name: "admin_session", Value: auth.Sign("alex")})
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

const page = `<!doctype html><title>x</title><script>1</script>`

func TestModelLifecycle(t *testing.T) {
	app := testApp(t)
	fields := map[string]string{"title": "My Box", "status": "draft"}

	if w := post(t, app.AdminSaveDesign, fields, map[string]string{"file": "\x89PNG\r\n\x1a\n"}); w.Code != 422 {
		t.Errorf("non-HTML upload: got %d, want 422", w.Code)
	}
	if w := post(t, app.AdminSaveDesign, fields, map[string]string{"file": page}); w.Code != 303 {
		t.Fatalf("save: got %d: %s", w.Code, w.Body)
	}
	if w := get(app.DesignFile, "/", "my-box", false); w.Code != 404 {
		t.Errorf("draft is public: %d", w.Code)
	}
	w := get(app.DesignFile, "/", "my-box", true)
	csp := w.Header().Get("Content-Security-Policy")
	if w.Code != 200 || w.Body.String() != page || !strings.HasPrefix(csp, "sandbox ") || strings.Contains(csp, "allow-same-origin") {
		t.Errorf("model file must be served sandboxed: %d %q", w.Code, csp)
	}

	// A post embedding a draft model hides it from visitors, then shows it once published.
	if w := post(t, app.AdminCreatePost, map[string]string{"title": "Hello", "content": "## Part\n\n{{model:my-box}}\n\n`{{model:my-box}}`", "status": "published", "tags": "wood", "stage": "in progress"}, nil); w.Code != 303 {
		t.Fatalf("create post: %d %s", w.Code, w.Body)
	}
	if b := get(app.ViewPost, "/post/hello", "", false).Body.String(); strings.Contains(b, "/models/my-box/file") || !strings.Contains(b, `href="#part"`) {
		t.Error("draft model leaked into post, or contents list missing")
	}
	fields["id"], fields["status"], fields["title"] = "1", "published", "Renamed"
	if w := post(t, app.AdminSaveDesign, fields, nil); w.Code != 303 {
		t.Fatalf("update: %d", w.Code)
	}
	if b := get(app.ViewPost, "/post/hello", "", false).Body.String(); strings.Count(b, `data-src="/models/my-box/file"`) != 1 {
		t.Error("published model should appear once; the one in code stays as text")
	}
	for name, h := range map[string]http.HandlerFunc{"/": app.Home, "/models": app.ListDesigns, "/blog": app.Blog, "/about": app.About} {
		if w := get(h, name, "", false); w.Code != 200 || !strings.Contains(w.Body.String(), "</html>") {
			t.Errorf("%s: %d, or page cut short", name, w.Code)
		}
	}

	post(t, app.AdminDeleteDesign, map[string]string{"id": "1"}, nil)
	if w := get(app.ViewDesign, "/", "my-box", true); w.Code != 404 {
		t.Errorf("deleted model still served: %d", w.Code)
	}
	if w := post(t, app.AdminSaveDesign, map[string]string{"title": "My Box"}, map[string]string{"file": page}); w.Code != 303 {
		t.Errorf("reusing a deleted model's name: %d", w.Code)
	}
}

func TestDraftPostKeepsTags(t *testing.T) {
	app := testApp(t)
	post(t, app.AdminCreatePost, map[string]string{"title": "A", "content": "b", "status": "draft", "tags": "go, wood"}, nil)
	p, err := app.DB.GetPostByID(1)
	if err != nil || strings.Join(p.Tags, ",") != "go,wood" {
		t.Fatalf("tags lost: %v %v", p, err)
	}
}

func TestLocalReferences(t *testing.T) {
	got := localReferences([]byte(`<script src="three.js"></script><script src="https://cdn/x.js"></script><img src="data:,"><script>'<img src="no.png">'</script>`))
	if strings.Join(got, ",") != "three.js" {
		t.Errorf("got %v", got)
	}
}

func TestDesignPathIsNotPublic(t *testing.T) {
	os.Unsetenv("DESIGN_PATH")
	t.Setenv("DB_PATH", "/app/data/treichler.db")
	if p := config.Load().DesignPath; p != "/app/data/designs" {
		t.Errorf("got %s", p)
	}
}

func TestBlogFiltersByKind(t *testing.T) {
	app := testApp(t)
	for _, k := range []string{"project", "thought"} {
		post(t, app.AdminCreatePost, map[string]string{"title": "A " + k, "content": "x", "status": "published", "kind": k}, nil)
	}
	for q, want := range map[string][2]bool{"": {true, true}, "?kind=project": {true, false}, "?kind=thought": {false, true}, "?kind=junk": {true, true}} {
		b := get(app.Blog, "/blog"+q, "", false).Body.String()
		if got := [2]bool{strings.Contains(b, "/post/a-project"), strings.Contains(b, "/post/a-thought")}; got != want {
			t.Errorf("%q: got %v, want %v", q, got, want)
		}
	}
}

func TestExcerpt(t *testing.T) {
	if got := excerpt("", "# Head\n\nOne *two*.\n\n{{model:x}}\n\n    code\n\nThrée & four", 12); got != "One two. Thr…" {
		t.Errorf("got %q", got)
	}
}

func TestHomeListsNewestPostsFirst(t *testing.T) {
	app := testApp(t)
	for _, title := range []string{"Older", "Newer", "Hidden"} {
		status := "published"
		if title == "Hidden" {
			status = "draft"
		}
		post(t, app.AdminCreatePost, map[string]string{"title": title, "content": "x", "status": status}, nil)
	}
	if _, err := app.DB.Conn.Exec(`UPDATE posts SET created_at = '2020-01-02 03:04:05' WHERE slug = 'older'`); err != nil {
		t.Fatal(err)
	}
	b := get(app.Home, "/", "", false).Body.String()
	newer, older := strings.Index(b, "/post/newer"), strings.Index(b, "/post/older")
	if newer < 0 || older < newer || strings.Contains(b, "/post/hidden") || !strings.Contains(b, "Jan 2, 2020") {
		t.Errorf("want newer, then older, and no draft: %d %d", newer, older)
	}
}
