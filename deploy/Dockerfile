FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG TARGETOS TARGETARCH
ARG VERSION=0.1.1
RUN ver="${VERSION#v}" && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X github.com/rejisterjack/keywarden/internal/version.Version=${ver}" -o /out/keywarden ./cmd/keywarden

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/keywarden /keywarden
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/keywarden"]
CMD ["serve"]
