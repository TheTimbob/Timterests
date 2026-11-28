package web

import (
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"

	apperrors "timterests/internal/errors"
	"timterests/internal/storage"
)

// ImageHandler streams an image from storage, refusing anything outside images/.
func ImageHandler(w http.ResponseWriter, r *http.Request, s storage.Storage) {
	key := path.Clean(strings.TrimPrefix(r.URL.Path, "/storage/"))

	if !strings.HasPrefix(key, "images/") || !filepath.IsLocal(key) {
		HandleError(w, r, apperrors.NotFound(errors.New("image not found")), "ImageHandler", "validateKey")

		return
	}

	file, err := s.GetFile(r.Context(), key)
	if errors.Is(err, storage.ErrNotFound) {
		HandleError(w, r, apperrors.NotFound(err), "ImageHandler", "getFile")

		return
	}

	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "ImageHandler", "getFile")

		return
	}

	defer func() {
		closeErr := file.Close()
		if closeErr != nil {
			log.Printf("ImageHandler: failed to close %s: %v", key, closeErr)
		}
	}()

	contentType := mime.TypeByExtension(path.Ext(key))
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}

	_, err = io.Copy(w, file)
	if err != nil {
		log.Printf("ImageHandler: failed to write response: %v", err)
	}
}
