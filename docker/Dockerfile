FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /mautrix-mybb ./cmd/mautrix-mybb

FROM alpine:3.23
RUN adduser -D -H -u 10001 bridge
COPY --from=build /mautrix-mybb /usr/local/bin/mautrix-mybb
USER bridge
ENTRYPOINT ["/usr/local/bin/mautrix-mybb"]
CMD ["-config", "/data/config.yaml"]
