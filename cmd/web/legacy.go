package web

import (
	"net/http"

	"timterests/internal/auth"
	apperrors "timterests/internal/errors"
	"timterests/internal/model"
	"timterests/internal/service"
	"timterests/internal/storage"
)

// LegacyArticleRedirect sends an old /article?id= link to the article's slug URL.
func LegacyArticleRedirect(w http.ResponseWriter, r *http.Request, s storage.Storage, id string) {
	articles, err := service.ListArticles(r.Context(), s, "all")
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "LegacyArticleRedirect", "listArticles")

		return
	}

	docs := make([]*model.Document, len(articles))
	for i := range articles {
		docs[i] = &articles[i].Document
	}

	redirectToSlug(w, r, docs, id, "/articles/", "LegacyArticleRedirect")
}

// LegacyProjectRedirect sends an old /project?id= link to the project's slug URL.
func LegacyProjectRedirect(w http.ResponseWriter, r *http.Request, s storage.Storage, id string) {
	projects, err := service.ListProjects(r.Context(), s, "all")
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "LegacyProjectRedirect", "listProjects")

		return
	}

	docs := make([]*model.Document, len(projects))
	for i := range projects {
		docs[i] = &projects[i].Document
	}

	redirectToSlug(w, r, docs, id, "/projects/", "LegacyProjectRedirect")
}

// LegacyBookRedirect sends an old /book?id= link to the book's slug URL.
func LegacyBookRedirect(w http.ResponseWriter, r *http.Request, s storage.Storage, id string) {
	books, err := service.ListBooks(r.Context(), s, "all")
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "LegacyBookRedirect", "listBooks")

		return
	}

	docs := make([]*model.Document, len(books))
	for i := range books {
		docs[i] = &books[i].Document
	}

	redirectToSlug(w, r, docs, id, "/reading-list/", "LegacyBookRedirect")
}

// LegacyLetterRedirect sends an old /letter?id= link to the letter's slug URL.
func LegacyLetterRedirect(w http.ResponseWriter, r *http.Request, s storage.Storage, id string, a *auth.Auth) {
	if !a.IsAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)

		return
	}

	letters, err := service.ListLetters(r.Context(), s, "all")
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "LegacyLetterRedirect", "listLetters")

		return
	}

	docs := make([]*model.Document, len(letters))
	for i := range letters {
		docs[i] = &letters[i].Document
	}

	redirectToSlug(w, r, docs, id, "/letters/", "LegacyLetterRedirect")
}

// redirectToSlug permanently redirects to prefix plus the slug of the document with id, or renders not found.
func redirectToSlug(w http.ResponseWriter, r *http.Request, docs []*model.Document, id, prefix, op string) {
	for _, doc := range docs {
		if doc.ID == id {
			http.Redirect(w, r, prefix+doc.Slug(), http.StatusMovedPermanently)

			return
		}
	}

	HandleError(w, r, apperrors.NotFound(nil), op, "findDocument")
}
