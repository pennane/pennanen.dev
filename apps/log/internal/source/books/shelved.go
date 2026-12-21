package books

import "github.com/pennane/pennanen.dev/apps/log/internal/record/reading"

type Site struct {
	Row  string
	Take string
}

type ShelvedBook struct {
	Title       string
	Authors     []string
	Translators []string
	ISBN        string
	Format      reading.Format
	Shelf       reading.Shelf
	Rating      *float64
	Review      string
	LastRead    string
	DateAdded   string
}
