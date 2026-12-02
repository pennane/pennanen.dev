package spotify

import (
	"bytes"
	"encoding/json"
	"slices"
)

var unreadKeys = []string{"available_markets", "href", "uri", "external_urls", "preview_url"}

func trimmed(body []byte) []byte {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return body
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(dropUnread(value)) != nil {
		return body
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n"))
}

func dropUnread(value any) any {
	switch v := value.(type) {
	case map[string]any:
		for key, inner := range v {
			if slices.Contains(unreadKeys, key) {
				delete(v, key)
				continue
			}
			v[key] = dropUnread(inner)
		}
	case []any:
		for i, inner := range v {
			v[i] = dropUnread(inner)
		}
	}
	return value
}
