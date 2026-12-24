package kind

import (
	"slices"
)

type FieldUse string

const (
	FilterUse FieldUse = "filter"
	ColumnUse FieldUse = "column"
	PageUse   FieldUse = "page"
	RowUse    FieldUse = "row"
	BylineUse FieldUse = "byline"
)

var FieldUses = []FieldUse{FilterUse, ColumnUse, PageUse, RowUse, BylineUse}

var StatusUses = []FieldUse{FilterUse, ColumnUse, PageUse, RowUse}

type PublicField struct {
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Type        FieldType  `json:"type"`
	Take        string     `json:"take,omitempty"`
	DefaultUses []FieldUse `json:"defaultUses"`
	Buckets     []int64    `json:"buckets,omitempty"`
}

const takeFieldSeparator = "."

var placedFields = map[string]struct{}{
	FieldTitle: {},
	"link":     {},
}

type PictureField struct {
	Key   string `json:"key"`
	Shape Shape  `json:"shape"`
}

func (k Kind) Pictures() []PictureField {
	pictures := []PictureField{}
	for _, f := range k.Fields {
		if f.Type == Picture && f.Reach == Everyone {
			pictures = append(pictures, PictureField{Key: f.Name, Shape: f.Shape})
		}
	}
	return pictures
}

func (k Kind) PublicFields() []PublicField {
	fields := []PublicField{}
	for _, f := range k.Fields {
		if _, placed := placedFields[f.Name]; placed || f.Type == Picture || f.Reach == OnlyAP {
			continue
		}
		fields = append(fields, publicField(f.Name, f))
	}
	for _, t := range k.Takes {
		for _, f := range t.Fields {
			if f.Reach == OnlyAP || t.IsPrivate(f.Name) {
				continue
			}
			field := publicField(t.Source+takeFieldSeparator+f.Name, f)
			field.Take = t.Source
			field.DefaultUses = slices.DeleteFunc(field.DefaultUses, func(use FieldUse) bool { return use == PageUse })
			fields = append(fields, field)
		}
	}
	return fields
}

func (k Kind) PublicField(key string) (PublicField, bool) {
	for _, f := range k.PublicFields() {
		if f.Key == key {
			return f, true
		}
	}
	return PublicField{}, false
}

func publicField(key string, f Field) PublicField {
	return PublicField{Key: key, Name: f.Name, Type: f.Type, DefaultUses: f.Type.defaultUses(), Buckets: f.Buckets}
}

func (t FieldType) defaultUses() []FieldUse {
	switch t {
	case PartialDate, Number:
		return []FieldUse{FilterUse, ColumnUse, PageUse}
	case Int, StringList:
		return []FieldUse{FilterUse, PageUse}
	case Text:
		return []FieldUse{PageUse}
	}
	return []FieldUse{}
}

func (t FieldType) Sortable() bool {
	switch t {
	case PartialDate, Number, Int, Text:
		return true
	}
	return false
}

func (k Kind) PrivateFieldNames() []string {
	names := []string{}
	for _, f := range k.Fields {
		if f.Reach == OnlyAP {
			names = append(names, f.Name)
		}
	}
	return names
}
