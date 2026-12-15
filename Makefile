.PHONY: test build vet fmt cover profile binaries local-llm llama.cpp

test:
	go test -count=1 ./...

build:
	go build ./...

vet:
	go vet ./...

fmt:
	gofmt -w ./

cover:
	go test -cover ./...

profile:
	./profile.sh
