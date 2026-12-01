package spotify

import (
	"bytes"
	"encoding/json"
)

const marketsKey = "available_markets"

func withoutMarkets(body []byte) []byte {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return body
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(dropMarkets(value)) != nil {
		return body
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n"))
}

func dropMarkets(value any) any {
	switch v := value.(type) {
	case map[string]any:
		delete(v, marketsKey)
		for key, inner := range v {
			v[key] = dropMarkets(inner)
		}
	case []any:
		for i, inner := range v {
			v[i] = dropMarkets(inner)
		}
	}
	return value
}
