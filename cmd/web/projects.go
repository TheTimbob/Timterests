package web

import (
	"net/http"
	"reflect"

	apperrors "timterests/internal/errors"

	"timterests/internal/model"
	"timterests/internal/service"
	"timterests/internal/storage"
)

// ProjectsPageHandler renders the full projects page.
func ProjectsPageHandler(w http.ResponseWriter, r *http.Request, s storage.Storage, currentTag, design string) {
	var tags []string

	projects, err := service.ListProjects(r.Context(), s, currentTag)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "ProjectsPageHandler", "listProjects")

		return
	}

	for i := range projects {
		v := reflect.ValueOf(projects[i])
		tags = storage.GetTags(v, tags)
	}

	err = renderHTML(w, r, http.StatusOK, ProjectsListPage(projects, tags, design))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "ProjectsPageHandler", "render")
	}
}

// ProjectsListHandler renders just the project list, for the page's filter controls.
func ProjectsListHandler(w http.ResponseWriter, r *http.Request, s storage.Storage, currentTag, design string) {
	projects, err := service.ListProjects(r.Context(), s, currentTag)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "ProjectsListHandler", "listProjects")

		return
	}

	err = renderHTML(w, r, http.StatusOK, ProjectsList(projects, design))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "ProjectsListHandler", "render")
	}
}

func GetProjectHandler(w http.ResponseWriter, r *http.Request, s storage.Storage, projectID string) {
	projects, err := service.ListProjects(r.Context(), s, "all")
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "GetProjectHandler", "listProjects")

		return
	}

	for _, project := range projects {
		if project.ID == projectID {
			body, err := s.GetDocumentBody(r.Context(), project.S3Key)
			if err != nil {
				HandleError(w, r, apperrors.NotFound(err), "GetProjectHandler", "getBody")

				return
			}

			dc := model.DisplayContent{
				ID:    project.ID,
				S3Key: project.S3Key,
				Body:  body,
			}

			err = renderHTML(w, r, http.StatusOK, ProjectPage(project, dc, project.Repository, project.Timespan()))
			if err != nil {
				HandleError(w, r, apperrors.RenderFailed(err), "GetProjectHandler", "render")

				return
			}

			return
		}
	}

	HandleError(w, r, apperrors.NotFound(nil), "GetProjectHandler", "findProject")
}
