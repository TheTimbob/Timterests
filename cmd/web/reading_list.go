package web

import (
	"net/http"
	"reflect"

	apperrors "timterests/internal/errors"

	"timterests/internal/model"
	"timterests/internal/service"
	"timterests/internal/storage"
)

// ReadingListPageHandler renders the full reading list page.
func ReadingListPageHandler(w http.ResponseWriter, r *http.Request, s storage.Storage, currentTag, design string) {
	var tags []string

	books, err := service.ListBooks(r.Context(), s, currentTag)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "ReadingListPageHandler", "listBooks")

		return
	}

	for i := range books {
		v := reflect.ValueOf(books[i])
		tags = storage.GetTags(v, tags)
	}

	err = renderHTML(w, r, http.StatusOK, ReadingListPage(books, tags, design))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "ReadingListPageHandler", "render")
	}
}

// ReadingListListHandler renders just the book list, for the page's filter controls.
func ReadingListListHandler(w http.ResponseWriter, r *http.Request, s storage.Storage, currentTag, design string) {
	books, err := service.ListBooks(r.Context(), s, currentTag)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "ReadingListListHandler", "listBooks")

		return
	}

	err = renderHTML(w, r, http.StatusOK, ReadingListList(books, design))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "ReadingListListHandler", "render")
	}
}

func GetReadingListBook(w http.ResponseWriter, r *http.Request, s storage.Storage, bookID string) {
	books, err := service.ListBooks(r.Context(), s, "all")
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "GetReadingListBook", "listBooks")

		return
	}

	for _, book := range books {
		if book.ID == bookID {
			body, err := s.GetDocumentBody(r.Context(), book.S3Key)
			if err != nil {
				HandleError(w, r, apperrors.NotFound(err), "GetReadingListBook", "getBody")

				return
			}

			dc := model.DisplayContent{
				ID:    book.ID,
				S3Key: book.S3Key,
				Body:  body,
			}

			err = renderHTML(w, r, http.StatusOK, BookPage(book, dc))
			if err != nil {
				HandleError(w, r, apperrors.RenderFailed(err), "GetReadingListBook", "render")

				return
			}

			return
		}
	}

	HandleError(w, r, apperrors.NotFound(nil), "GetReadingListBook", "findBook")
}
