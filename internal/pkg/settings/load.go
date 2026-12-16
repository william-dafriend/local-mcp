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

func Required[T any](key string, from func(string) (T, error)) T {
	if os.Getenv(key) == "" {
		panic(fmt.Errorf("environment variable %v is required", key))
	}
	c, err := from(key)
	if err != nil {
		panic(err)
	}
	return c
}

func Optional[T any](key string, from func(string) (T, error)) T {
	var empty T
	c, err := from(key)
	if err != nil {
		return empty
	}
	return c
}

func Valid[T any](key string, from func(string) (T, error)) T {
	t, err := from(key)
	if err != nil {
		panic(err)
	}
	return t
}
