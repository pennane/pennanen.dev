package sleeves

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/pennane/pennanen.dev/apps/log/internal/store"
)

type API struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func (a API) call(ctx context.Context, method, path string, body any, into any) error {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(a.BaseURL, "/")+path, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := a.HTTP
	if client == nil {
		client = &http.Client{Timeout: time.Minute}
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		detail, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return fmt.Errorf("%s %s: status %d: %s", method, path, res.StatusCode, strings.TrimSpace(string(detail)))
	}
	if into == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(into)
}

func (a API) OwnedAlbums(ctx context.Context) ([]store.OwnedAlbum, error) {
	var owned []store.OwnedAlbum
	return owned, a.call(ctx, http.MethodGet, "/admin/albums/owned", nil, &owned)
}

func (a API) SetSleevePhoto(ctx context.Context, itemID int64, side store.SleeveSide, photo store.SleevePhoto) error {
	return a.call(ctx, http.MethodPut, fmt.Sprintf("/admin/items/%d/sleeve/%s", itemID, side), photo, nil)
}
