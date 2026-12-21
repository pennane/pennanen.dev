package books

import "github.com/pennane/pennanen.dev/apps/log/internal/record/reading"

type Site struct {
	Row  string
	Take string
}

type ShelvedBook struct {
	Title       string         `json:"title"`
	Authors     []string       `json:"authors,omitempty"`
	Translators []string       `json:"translators,omitempty"`
	ISBN        string         `json:"isbn,omitempty"`
	Format      reading.Format `json:"format,omitempty"`
	Shelf       reading.Shelf  `json:"shelf"`
	Rating      *float64       `json:"rating,omitempty"`
	Review      string         `json:"review,omitempty"`
	LastRead    string         `json:"lastRead,omitempty"`
	DateAdded   string         `json:"dateAdded,omitempty"`
}
