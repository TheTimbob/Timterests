package web

import (
	"timterests/cmd/web/components"
	"timterests/internal/model"
)

// ArticleCard converts a model.Article to a Card component for display in lists.
func ArticleCard(a model.Article) components.Card {
	return components.Card{
		Title:     a.Title,
		Subtitle:  a.Subtitle,
		Date:      a.Date,
		Preview:   a.Preview,
		ImagePath: "",
		Get:       "/articles/" + a.Slug(),
		Tags:      a.Tags,
	}
}

// ProjectCard converts a model.Project to a Card component for display in lists.
func ProjectCard(p model.Project) components.Card {
	return components.Card{
		Title:     p.Title,
		Subtitle:  p.Subtitle,
		Date:      p.Timespan(),
		Preview:   p.Preview,
		ImagePath: p.Image,
		Get:       "/projects/" + p.Slug(),
		Tags:      p.Tags,
	}
}

// LetterCard converts a model.Letter to a Card component for display in lists.
func LetterCard(l model.Letter) components.Card {
	return components.Card{
		Title:     l.Title,
		Subtitle:  l.Subtitle,
		Date:      l.Date,
		Preview:   l.Preview,
		ImagePath: "",
		Get:       "/letters/" + l.Slug(),
		Tags:      l.Tags,
	}
}

// BookCard converts a model.ReadingList to a Card component for display in lists.
func BookCard(r model.ReadingList) components.Card {
	return components.Card{
		Title:     r.Title,
		Subtitle:  r.Subtitle,
		Date:      "",
		Preview:   r.Preview,
		ImagePath: r.Image,
		Get:       "/reading-list/" + r.Slug(),
		Tags:      r.Tags,
	}
}
