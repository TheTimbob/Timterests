package web

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	"timterests/internal/auth"
	apperrors "timterests/internal/errors"
	"timterests/internal/model"
	"timterests/internal/service"
	"timterests/internal/storage"

	"github.com/a-h/templ"
)

type WriterFormData struct {
	Doc     model.Document
	Body    string
	DocType string
	Fields  templ.Component
}

func emptyFormData(docType string) WriterFormData {
	switch docType {
	case "projects":
		doc := model.Project{}

		return WriterFormData{Doc: doc.Document, DocType: "projects", Fields: ProjectFormContent(&doc)}
	case "reading-list":
		doc := model.ReadingList{}

		return WriterFormData{Doc: doc.Document, DocType: "reading-list", Fields: BookFormContent(&doc)}
	case "letters":
		doc := model.Letter{}

		return WriterFormData{Doc: doc.Document, DocType: "letters", Fields: LetterFormContent(&doc)}
	default:
		doc := model.Article{}

		return WriterFormData{Doc: doc.Document, DocType: "articles", Fields: ArticleFormContent(&doc)}
	}
}

func WriterPageHandler(
	w http.ResponseWriter,
	r *http.Request,
	s storage.Storage,
	docType, key string,
	typeID int,
	a *auth.Auth) {
	var (
		data WriterFormData
		err  error
	)

	if !a.IsAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)

		return
	}

	if key != "" {
		data, err = getTypeContentRaw(r.Context(), docType, key, typeID, s)
		if err != nil {
			HandleError(w, r, apperrors.StorageFailed(err), "WriterPageHandler", "loadDocument")

			return
		}
	} else {
		data = emptyFormData(docType)
	}

	err = renderHTML(w, r, http.StatusOK, WriterPage(data))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "WriterPageHandler", "render")
	}
}

// WriterFormHandler renders an empty form for docType, for the writer's type picker.
func WriterFormHandler(w http.ResponseWriter, r *http.Request, docType string, a *auth.Auth) {
	if !a.IsAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)

		return
	}

	err := renderHTML(w, r, http.StatusOK, WriterFormContent(emptyFormData(docType)))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "WriterFormHandler", "render")
	}
}

func WriteDocumentHandler(w http.ResponseWriter, r *http.Request, s storage.Storage, a *auth.Auth) {
	if !a.IsAuthenticated(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)

		return
	}

	if r.Method != http.MethodPost {
		HandleError(w, r, apperrors.MethodNotAllowed(), "WriteDocumentHandler", "checkMethod")

		return
	}

	formData, err := extractFormData(r)
	if err != nil {
		HandleError(w, r, apperrors.ParseFormFailed(err), "WriteDocumentHandler", "extractForm")

		return
	}

	docType, err := extractDocType(formData)
	if err != nil {
		HandleError(w, r, apperrors.BadRequest(err), "WriteDocumentHandler", "extractDocType")

		return
	}

	slug, err := generateSlug(formData, docType)
	if err != nil {
		HandleError(w, r, apperrors.BadRequest(err), "WriteDocumentHandler", "generateSlug")

		return
	}

	if !slices.Contains(DocTypes(), docType) {
		HandleError(w, r,
			apperrors.BadRequest(fmt.Errorf("unknown document type %q", docType)),
			"WriteDocumentHandler", "validateDocType")

		return
	}

	yamlKey := path.Clean(docType + "/" + slug + ".yaml")
	mdKey := path.Clean(docType + "/" + slug + ".md")

	if path.Dir(yamlKey) != docType {
		HandleError(w, r, apperrors.BadRequest(errors.New("invalid document key")), "WriteDocumentHandler", "validateKey")

		return
	}

	meta, body, err := storage.RenderMarkdownDocument(formData)
	if err != nil {
		HandleError(w, r, apperrors.BadRequest(err), "WriteDocumentHandler", "renderDocument")

		return
	}

	err = s.WriteFile(r.Context(), mdKey, body)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "WriteDocumentHandler", "writeMd")

		return
	}

	err = s.WriteFile(r.Context(), yamlKey, meta)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "WriteDocumentHandler", "writeYaml")

		return
	}

	http.Redirect(w, r, "/writer", http.StatusSeeOther)
}

func loadRawDoc[T any, PT interface {
	*T
	model.MetaSetter
}](ctx context.Context, key, idStr string, s storage.Storage) (model.Content[T], error) {
	var doc T
	PT(&doc).SetMeta(idStr, key)

	err := s.GetPreparedFile(ctx, key, PT(&doc))
	if err != nil {
		return model.Content[T]{}, fmt.Errorf("failed to get raw file: %w", err)
	}

	body, err := s.GetDocumentBodyRaw(ctx, key)
	if err != nil {
		log.Printf("loadRawDoc: failed to get raw body, leaving empty: %v", err)

		body = ""
	}

	return model.Content[T]{Doc: doc, Body: StripDocumentHeaders(body)}, nil
}

// StripDocumentHeaders removes the "# Title\n## Subtitle\n\n" prefix that
// MarkdownBody prepends, so the writer textarea shows only body content.
func StripDocumentHeaders(raw string) string {
	lines := strings.SplitN(raw, "\n", 4)
	if len(lines) >= 2 &&
		strings.HasPrefix(lines[0], "# ") &&
		strings.HasPrefix(lines[1], "## ") {
		if len(lines) == 4 {
			return lines[3]
		}

		return ""
	}

	return raw
}

func getTypeContentRaw(ctx context.Context, docType, key string, id int, s storage.Storage) (WriterFormData, error) {
	idStr := strconv.Itoa(id)

	switch docType {
	case "articles":
		c, err := loadRawDoc[model.Article](ctx, key, idStr, s)
		if err != nil {
			return WriterFormData{}, err
		}

		return WriterFormData{Doc: c.Doc.Document, Body: c.Body, DocType: "articles", Fields: ArticleFormContent(&c.Doc)}, nil
	case "projects":
		c, err := loadRawDoc[model.Project](ctx, key, idStr, s)
		if err != nil {
			return WriterFormData{}, err
		}

		return WriterFormData{Doc: c.Doc.Document, Body: c.Body, DocType: "projects", Fields: ProjectFormContent(&c.Doc)}, nil
	case "reading-list":
		c, err := loadRawDoc[model.ReadingList](ctx, key, idStr, s)
		if err != nil {
			return WriterFormData{}, err
		}

		return WriterFormData{Doc: c.Doc.Document, Body: c.Body, DocType: "reading-list",
			Fields: BookFormContent(&c.Doc)}, nil
	case "letters":
		c, err := loadRawDoc[model.Letter](ctx, key, idStr, s)
		if err != nil {
			return WriterFormData{}, err
		}

		return WriterFormData{Doc: c.Doc.Document, Body: c.Body, DocType: "letters", Fields: LetterFormContent(&c.Doc)}, nil
	default:
		return WriterFormData{}, fmt.Errorf("unsupported document type: %s", docType)
	}
}

func extractFormData(r *http.Request) (map[string]any, error) {
	err := r.ParseForm()
	if err != nil {
		return nil, fmt.Errorf("failed to parse form: %w", err)
	}

	formData := make(map[string]any)

	for key, values := range r.Form {
		if key == "tags" {
			tags := strings.Split(values[0], ",")
			for i, tag := range tags {
				tags[i] = strings.TrimSpace(tag)
			}

			formData[key] = tags
		} else if len(values) > 0 {
			formData[key] = values[0]
		}
	}

	return formData, nil
}

func extractDocType(formData map[string]any) (string, error) {
	docTypeAny, ok := formData["document-type"]
	if !ok {
		return "", errors.New("missing document type in form data")
	}

	docType, ok := docTypeAny.(string)
	if !ok || strings.TrimSpace(docType) == "" {
		return "", errors.New("invalid or missing document type in form data")
	}

	delete(formData, "document-type")

	return docType, nil
}

func generateSlug(formData map[string]any, docType string) (string, error) {
	title, ok := formData["title"].(string)
	if !ok || strings.TrimSpace(title) == "" {
		return "", errors.New("invalid or missing title in form data")
	}

	sanitizedTitle := storage.SanitizeFilename(title)

	if docType == "articles" {
		articleDate, ok := formData["date"].(string)
		if !ok {
			return "", errors.New("invalid date in form data")
		}

		articleDate = service.FormatArticleDateForFilename(articleDate)

		return fmt.Sprintf("%s-%s", sanitizedTitle, articleDate), nil
	}

	return sanitizedTitle, nil
}
