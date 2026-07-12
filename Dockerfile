# --- build stage ---
FROM golang:1.22-alpine AS build

WORKDIR /src

# Cache module downloads.
COPY go.mod go.sum* ./
RUN go mod download

COPY . .

# version can be overridden at build time: --build-arg VERSION=v1.2.3
ARG VERSION=dev

# Static, self-contained binary.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/prometheus-s3-exporter ./cmd/prometheus-s3-exporter

# --- runtime stage ---
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/prometheus-s3-exporter /prometheus-s3-exporter

EXPOSE 8080
USER nonroot:nonroot

ENTRYPOINT ["/prometheus-s3-exporter"]
