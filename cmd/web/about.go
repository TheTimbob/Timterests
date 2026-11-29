package web

import (
	"net/http"
	"strings"

	apperrors "timterests/internal/errors"
	"timterests/internal/storage"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/a-h/templ"
)

type Experience struct {
	Company     string `yaml:"company"`
	Role        string `yaml:"role"`
	StartDate   string `yaml:"startDate"`
	EndDate     string `yaml:"endDate"`
	Description string `yaml:"description"`
	Location    string `yaml:"location"`
}

type Education struct {
	Institution string `yaml:"institution"`
	Degree      string `yaml:"degree"`
	StartDate   string `yaml:"startDate"`
	EndDate     string `yaml:"endDate"`
	Description string `yaml:"description"`
	Location    string `yaml:"location"`
}

type Skill struct {
	Name        string   `yaml:"name"`
	Items       []string `yaml:"items"`
	Description string   `yaml:"description"`
}

type About struct {
	Title      string       `yaml:"title"`
	Subtitle   string       `yaml:"subtitle"`
	Body       string       `yaml:"-"`
	Name       string       `yaml:"name"`
	Specialty  string       `yaml:"specialty"`
	Location   string       `yaml:"location"`
	GitHub     string       `yaml:"github"`
	Email      string       `yaml:"email"`
	Experience []Experience `yaml:"experience"`
	Education  []Education  `yaml:"education"`
	Skills     []Skill      `yaml:"skills"`
}

// loadAbout reads the about document, writing the error response itself when it fails.
func loadAbout(w http.ResponseWriter, r *http.Request, s storage.Storage) (About, bool) {
	var about About

	prefix := "about/"

	aboutFile, err := s.ListObjects(r.Context(), prefix)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "AboutHandler", "listObjects")

		return about, false
	}

	if len(aboutFile) == 0 {
		HandleError(w, r, apperrors.NotFound(nil), "AboutHandler", "findAbout")

		return about, false
	}

	var key string

	for _, obj := range aboutFile {
		k := aws.ToString(obj.Key)
		if strings.HasSuffix(k, ".yaml") {
			key = k

			break
		}
	}

	if key == "" {
		HandleError(w, r, apperrors.NotFound(nil), "AboutHandler", "getKey")

		return about, false
	}

	err = s.GetPreparedFile(r.Context(), key, &about)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "AboutHandler", "getPreparedFile")

		return about, false
	}

	body, err := s.GetDocumentBody(r.Context(), key)
	if err != nil {
		HandleError(w, r, apperrors.StorageFailed(err), "AboutHandler", "getDocumentBody")

		return about, false
	}

	about.Body = body
	about.GitHub = strings.TrimSpace(about.GitHub)
	about.Email = strings.TrimSpace(about.Email)

	return about, true
}

// AboutHandler renders the full about page.
func AboutHandler(w http.ResponseWriter, r *http.Request, s storage.Storage) {
	about, ok := loadAbout(w, r, s)
	if !ok {
		return
	}

	err := renderHTML(w, r, http.StatusOK, AboutForm(about))
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "AboutHandler", "render")
	}
}

// AboutTabHandler renders one about tab, defaulting to the bio.
func AboutTabHandler(w http.ResponseWriter, r *http.Request, s storage.Storage, tab string) {
	about, ok := loadAbout(w, r, s)
	if !ok {
		return
	}

	var component templ.Component

	switch tab {
	case "education":
		component = EducationTab(about.Education)
	case "work":
		component = ExperienceTab(about.Experience)
	case "skills":
		component = SkillsTab(about.Skills)
	default:
		component = BioTab(about)
	}

	err := renderHTML(w, r, http.StatusOK, component)
	if err != nil {
		HandleError(w, r, apperrors.RenderFailed(err), "AboutTabHandler", "render")
	}
}
