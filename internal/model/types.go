// Package model provides data models and types for the timterests application.
package model

import (
	"path"
	"strings"
)

// Document represents the base structure for various content types.
type Document struct {
	ID       string
	S3Key    string
	Title    string   `validate:"required" yaml:"title"`
	Subtitle string   `yaml:"subtitle"`
	Preview  string   `yaml:"preview"`
	Tags     []string `yaml:"tags"`
}

// SetMeta sets the ID and S3Key fields on the document.
func (d *Document) SetMeta(id, key string) {
	d.ID = id
	d.S3Key = key
}

// Slug returns the document's stable URL segment: its filename without the extension.
func (d *Document) Slug() string {
	return strings.TrimSuffix(path.Base(d.S3Key), path.Ext(d.S3Key))
}

// DisplayContent holds the minimal document identity (ID, S3Key) paired with its body content.
// This is used for rendering documents, where only the ID/S3Key are needed for navigation/links.
type DisplayContent struct {
	ID    string
	S3Key string
	Body  string
}

// Content holds a document with its body for editor forms (raw markdown).
type Content[T any] struct {
	Doc  T
	Body string
}

type MetaSetter interface {
	SetMeta(id, key string)
}
