package request

import (
	"fmt"
	"io"
	"net/http"
)

func handle[T any](client *http.Client, req *http.Request, maxSize int64, decode func([]byte) (T, error)) (T, error) {
	var t T

	resp, err := client.Do(req)
	if err != nil {
		return t, err
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize))
	if err != nil {
		return t, err
	}
	defer func() {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()

	if resp.StatusCode >= http.StatusBadRequest {
		return t, fmt.Errorf("http %d from %s: %.200s", resp.StatusCode, req.URL, data)
	}

	c, err := decode(data)
	if err != nil {
		return t, err
	}
	return c, nil
}
