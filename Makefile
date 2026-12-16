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

IMAGE     ?= mcp/$(NAME)
TAG       ?= latest
PLATFORMS ?= linux/amd64,linux/arm64
BUILDER   ?= multiarch

.PHONY: image image-push check-name
check-name:
	$(if $(NAME),,$(error NAME is required, e.g. make image NAME=my-server))

# Native arch only, loaded into the local image store
image: check-name
	docker buildx build --load --build-arg NAME=$(NAME) \
		-f ./build/Dockerfile -t $(IMAGE):$(TAG) .
