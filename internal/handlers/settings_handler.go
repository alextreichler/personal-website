package handlers

import (
	"log/slog"
	"net/http"
)

func (app *App) AdminEditAbout(w http.ResponseWriter, r *http.Request) {
	app.Render(w, r, "admin_about.html", map[string]interface{}{
		"PageTitle": "Home and About", "Saved": r.URL.Query().Get("saved") != "",
		"About": app.setting("about"), "Headline": app.setting("headline"), "Intro": app.setting("intro"),
		"Projects": app.setting("projects"), "Offcuts": app.setting("offcuts"),
	})
}

func (app *App) AdminUpdateAbout(w http.ResponseWriter, r *http.Request) {
	err := r.ParseForm()
	if err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	for _, key := range []string{"about", "headline", "intro", "projects", "offcuts"} {
		if err := app.DB.UpdateSetting(key, r.FormValue(key)); err != nil {
			slog.Error("Error updating setting", "key", key, "error", err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}
	}

	http.Redirect(w, r, "/admin/about?saved=1", http.StatusSeeOther)
}
