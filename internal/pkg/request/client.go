package request

import (
	"net/http"
	"time"
)

func Client() *http.Client {
	return &http.Client{Timeout: time.Duration(10) * time.Second}
}
