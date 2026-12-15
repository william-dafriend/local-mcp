package request

import (
	"context"
	"net/http"
	"net/url"
)

func Get[T any](ctx context.Context, client *http.Client, url string, values url.Values, maxSize int64, encode func([]byte) (T, error), headers http.Header) (T, error) {
	var t T

	query := values.Encode()
	if query != "" {
		url += "?" + query
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return t, err
	}
	for k, vs := range headers {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}

	return handle(client, req, maxSize, encode)
}
