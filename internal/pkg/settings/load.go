package settings

import (
	"fmt"
	"os"
	"strconv"
)

func IntFromEnvVar(key string) (int, error) {
	value := 0
	if s := os.Getenv(key); s != "" {
		var err error
		if value, err = strconv.Atoi(s); err != nil {
			return value, fmt.Errorf("invalid %s %q: %w", key, s, err)
		}
	}
	return value, nil
}

func Required[T any](t T, err error) T {
	if err != nil {
		panic(err)
	}
	return t
}

func Optional[T any](t T, err error) T {
	var empty T
	if err != nil {
		return empty
	}
	return t
}
