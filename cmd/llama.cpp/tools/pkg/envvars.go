package pkg

import (
	"fmt"
	"os"
)

const (
	LLAMA_URL   = "LLAMA_URL"
	LLAMA_MODEL = "LLAMA_MODEL"
	MAXSIZE     = 1 << 20
)

func LlamaUrl() string {
	return os.Getenv(LLAMA_URL)
}

func LlamaModel() string {
	return os.Getenv(LLAMA_MODEL)
}

func SlotsUrl(baseUrl string) string {
	return fmt.Sprintf("%v/slots", baseUrl)
}
