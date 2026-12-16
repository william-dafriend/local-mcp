FROM golang:1.27-alpine AS build
ARG NAME
ENV CGO_ENABLED=0

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN go build -ldflags="-s -w" -o /go/bin/mcp-srv ./cmd/${NAME}

FROM docker.io/library/alpine:3.22 AS production

COPY --from=build --chmod=0750 /go/bin/mcp-srv /usr/local/bin/mcp-srv
CMD ["/usr/local/bin/mcp-srv"]
