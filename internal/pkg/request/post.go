package request

import (
	"bytes"
	"context"
	"net/http"
)

func Post[T any, P any](ctx context.Context, client *http.Client, url string, data T, encode func(T) ([]byte, error), maxSize int64, decode func([]byte) (P, error)) (P, error) {
	var p P

	body, err := encode(data)
	if err != nil {
		return p, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return p, err
	}
	req.Header.Set("Content-Type", "application/json")

	return handle(client, req, maxSize, decode)
}
