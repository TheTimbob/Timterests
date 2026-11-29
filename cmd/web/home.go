package web

import (
	"context"
	"net/http"
	"slices"

	apperrors "timterests/internal/errors"
	"timterests/internal/model"
	"timterests/internal/sections"
	"timterests/internal/service"
	"timterests/internal/storage"
)

// HomeHandler renders the home page, loading only the cards for public sections.
func HomeHandler(w http.ResponseWriter, r *http.Request, s storage.Storage) {
	visible := sections.FromContext(r.Context())

	var (
		latestArticle   *model.Article
		featuredProject *model.Project
		err             error
	)

	if visible.IsPublic("articles") {
		latestArticle, err = service.GetLatestArticle(r.Context(), s)
		if err != nil {
			HandleError(w, r, apperrors.StorageFailed(err), "HomeHandler", "getLatestArticle")

			return
		}
	}

	if visible.IsPublic("projects") {
		featuredProject, err = service.GetFeaturedProject(r.Context(), s, "Timterests")
		if err != nil {
			HandleError(w, r, apperrors.StorageFailed(err), "HomeHandler", "getFeaturedProject")

			return
		}
	}

	component := HomeForm(latestArticle, featuredProject)

	err = renderHTML(w, r, http.StatusOK, component)
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "HomeHandler", "render")
	}
}

// anyPublic reports whether any of the named sections is public.
func anyPublic(ctx context.Context, names ...string) bool {
	return slices.ContainsFunc(names, sections.FromContext(ctx).IsPublic)
}
