package web

import (
	"net/http"
	"reflect"

	apperrors "timterests/internal/errors"

	"timterests/internal/model"
	"timterests/internal/service"
	"timterests/internal/storage"
)

// ArticlesPageHandler renders the full articles page.
func ArticlesPageHandler(w http.ResponseWriter, r *http.Request, s storage.Storage, currentTag, design string) {
	var tags []string

	articles, err := service.ListArticles(r.Context(), s, currentTag)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "ArticlesPageHandler", "listArticles")

		return
	}

	for i := range articles {
		v := reflect.ValueOf(articles[i])
		tags = storage.GetTags(v, tags)
	}

	err = renderHTML(w, r, http.StatusOK, ArticlesListPage(articles, tags, design))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "ArticlesPageHandler", "render")
	}
}

// ArticlesListHandler renders just the article list, for the page's filter controls.
func ArticlesListHandler(w http.ResponseWriter, r *http.Request, s storage.Storage, currentTag, design string) {
	articles, err := service.ListArticles(r.Context(), s, currentTag)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "ArticlesListHandler", "listArticles")

		return
	}

	err = renderHTML(w, r, http.StatusOK, ArticlesList(articles, design))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "ArticlesListHandler", "render")
	}
}

func GetArticleHandler(w http.ResponseWriter, r *http.Request, s storage.Storage, articleID string) {
	articles, err := service.ListArticles(r.Context(), s, "all")
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "GetArticleHandler", "listArticles")

		return
	}

	for _, article := range articles {
		if article.ID == articleID {
			body, err := s.GetDocumentBody(r.Context(), article.S3Key)
			if err != nil {
				HandleError(w, r, apperrors.NotFound(err), "GetArticleHandler", "getBody")

				return
			}

			dc := model.DisplayContent{
				ID:    article.ID,
				S3Key: article.S3Key,
				Body:  body,
			}

			err = renderHTML(w, r, http.StatusOK, ArticlePage(article, dc))
			if err != nil {
				HandleError(w, r, apperrors.RenderFailed(err), "GetArticleHandler", "render")

				return
			}

			return
		}
	}

	HandleError(w, r, apperrors.NotFound(nil), "GetArticleHandler", "findArticle")
}

func FormatDateForFilename(dateStr string) string {
	return service.FormatArticleDateForFilename(dateStr)
}
