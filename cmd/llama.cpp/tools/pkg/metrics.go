package pkg

import (
	"fmt"
	"github.com/william-dafriend/local-mcp/internal/pkg/metrics"
	"net/http"
)

func MetricsState(client *http.Client) metrics.State {
	return metrics.State{
		Url:     urlBuilder(LlamaUrl(), LlamaModel()),
		Client:  client,
		MaxSize: MAXSIZE,
	}
}

func urlBuilder(url, model string) string {
	return fmt.Sprintf("%s/metrics?model=%s", url, model)
}
