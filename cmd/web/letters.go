package web

import (
	"net/http"
	"reflect"

	apperrors "timterests/internal/errors"

	"timterests/internal/auth"
	"timterests/internal/model"
	"timterests/internal/service"
	"timterests/internal/storage"
)

// LettersPageHandler renders the full letters page.
func LettersPageHandler(
	w http.ResponseWriter,
	r *http.Request,
	s storage.Storage,
	currentTag, design string,
	a *auth.Auth) {
	var tags []string

	if !a.IsAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)

		return
	}

	letters, err := service.ListLetters(r.Context(), s, currentTag)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "LettersPageHandler", "listLetters")

		return
	}

	for i := range letters {
		v := reflect.ValueOf(letters[i])
		tags = storage.GetTags(v, tags)
	}

	err = renderHTML(w, r, http.StatusOK, LettersListPage(letters, tags, design))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "LettersPageHandler", "render")
	}
}

// LettersListHandler renders just the letter list, for the page's filter controls.
func LettersListHandler(
	w http.ResponseWriter,
	r *http.Request,
	s storage.Storage,
	currentTag, design string,
	a *auth.Auth) {
	if !a.IsAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)

		return
	}

	letters, err := service.ListLetters(r.Context(), s, currentTag)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "LettersListHandler", "listLetters")

		return
	}

	err = renderHTML(w, r, http.StatusOK, LettersList(letters, design))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "LettersListHandler", "render")
	}
}

func GetLetterHandler(w http.ResponseWriter, r *http.Request, s storage.Storage, letterID string, a *auth.Auth) {
	authenticated := a.IsAuthenticated(r)
	if !authenticated {
		http.Redirect(w, r, "/login", http.StatusSeeOther)

		return
	}

	letters, err := service.ListLetters(r.Context(), s, "all")
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "GetLetterHandler", "listLetters")

		return
	}

	for _, letter := range letters {
		if letter.ID == letterID {
			body, err := s.GetDocumentBody(r.Context(), letter.S3Key)
			if err != nil {
				HandleError(w, r, apperrors.NotFound(err), "GetLetterHandler", "getBody")

				return
			}

			dc := model.DisplayContent{
				ID:    letter.ID,
				S3Key: letter.S3Key,
				Body:  body,
			}

			err = renderHTML(w, r, http.StatusOK, LetterPage(dc, authenticated))
			if err != nil {
				HandleError(w, r, apperrors.RenderFailed(err), "GetLetterHandler", "render")

				return
			}

			return
		}
	}

	HandleError(w, r, apperrors.NotFound(nil), "GetLetterHandler", "findLetter")
}
