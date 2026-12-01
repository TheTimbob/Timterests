package web

import (
	"log"
	"net/http"

	apperrors "timterests/internal/errors"

	"timterests/internal/auth"
	"timterests/internal/sections"

	"github.com/a-h/templ"
)

func AdminPageHandler(w http.ResponseWriter, r *http.Request, a *auth.Auth) {
	var component templ.Component

	if !a.IsAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)

		return
	}

	component = AdminPage()

	err := renderHTML(w, r, http.StatusOK, component)
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "AdminPageHandler", "render")
	}
}

// sectionsSaved is the brief confirmation shown after the sections save.
const sectionsSaved = "Saved"

// AdminSectionsHandler saves the section visibility form and re-renders it.
func AdminSectionsHandler(w http.ResponseWriter, r *http.Request, st *sections.Store, a *auth.Auth) {
	if !a.IsAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)

		return
	}

	if r.Method != http.MethodPost {
		HandleError(w, r, apperrors.MethodNotAllowed(), "AdminSectionsHandler", "checkMethod")

		return
	}

	err := r.ParseForm()
	if err != nil {
		HandleError(w, r, apperrors.ParseFormFailed(err), "AdminSectionsHandler", "parseForm")

		return
	}

	settings := sections.Settings{}
	for _, name := range sections.Names() {
		settings[name] = r.FormValue(name)
	}

	message := sectionsSaved

	err = st.Save(r.Context(), settings)
	if err != nil {
		log.Printf("sections: failed to save: %v", err)

		settings = st.Get(r.Context())
		message = "Failed to save the sections. Please try again."
	}

	err = renderHTML(w, r, http.StatusOK, SectionsForm(settings, message))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "AdminSectionsHandler", "render")
	}
}
