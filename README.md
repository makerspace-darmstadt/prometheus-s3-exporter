# prometheus-s3-exporter

[![CI](https://github.com/makerspace-darmstadt/prometheus-s3-exporter/actions/workflows/ci.yml/badge.svg)](https://github.com/makerspace-darmstadt/prometheus-s3-exporter/actions/workflows/ci.yml)
[![Release](https://github.com/makerspace-darmstadt/prometheus-s3-exporter/actions/workflows/release.yml/badge.svg)](https://github.com/makerspace-darmstadt/prometheus-s3-exporter/actions/workflows/release.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/makerspace-darmstadt/prometheus-s3-exporter)](https://goreportcard.com/report/github.com/makerspace-darmstadt/prometheus-s3-exporter)
[![Go Version](https://img.shields.io/github/go-mod/go-version/makerspace-darmstadt/prometheus-s3-exporter)](go.mod)
[![Container image](https://img.shields.io/badge/ghcr.io-makerspace--darmstadt%2Fprometheus--s3--exporter-blue?logo=github)](https://github.com/makerspace-darmstadt/prometheus-s3-exporter/pkgs/container/prometheus-s3-exporter)

A small Prometheus exporter for **Hetzner Object Storage** (and any other
S3-compatible **Ceph RadosGW** endpoint). It exposes each bucket's object count
and used bytes **without ever listing objects** — the values come straight from
the `HEAD Bucket` response headers that RGW returns:

- `x-rgw-object-count`
- `x-rgw-bytes-used`

Each scrape issues exactly **one signed `HEAD` request per bucket**. No
`ListObjects` / `ListObjectsV2` calls are ever made, so cost and latency stay
flat regardless of how many objects a bucket holds.

## Contents

- [Supported endpoints](#supported-endpoints)
- [Metrics](#metrics)
- [How scraping works](#how-scraping-works)
- [Configuration](#configuration)
- [Deployment](#deployment)
  - [Container image](#container-image)
  - [Helm](#helm)
  - [docker-compose](#docker-compose)
  - [From source](#from-source)
- [Prometheus configuration](#prometheus-configuration)
- [Grafana dashboard](#grafana-dashboard)
- [Project layout](#project-layout)
- [Development](#development)
- [How it works internally](#how-it-works-internally)

## Supported endpoints

> [!IMPORTANT]
> This exporter only works against **Ceph RadosGW (RGW)** endpoints. It reads
> the `x-rgw-object-count` and `x-rgw-bytes-used` headers that RGW returns on a
> `HEAD Bucket` request. Endpoints that don't emit those headers will report
> `s3_bucket_scrape_success = 0` for every bucket — there is no fallback to
> `ListObjects`.

**Supported** — any Ceph RadosGW deployment, for example:

- **Hetzner Object Storage**
- Self-hosted **Ceph RadosGW** clusters
- Other providers whose object storage is backed by Ceph RGW

**Not supported** — S3-compatible services that are *not* RGW and therefore
don't return the `x-rgw-*` headers, for example:

- **Amazon S3**
- **MinIO**
- **Backblaze B2**, **Cloudflare R2**, **Wasabi**, Google Cloud Storage, and
  most other non-Ceph S3 implementations

If you need bucket metrics from a non-RGW endpoint, use a `ListObjects`-based
exporter such as [`ribbybibby/s3_exporter`](https://github.com/ribbybibby/s3_exporter)
instead — it works on any S3-compatible API at the cost of enumerating objects
on every scrape.

## Metrics

| Metric | Type | Labels | Description |
| --- | --- | --- | --- |
| `s3_bucket_objects_total` | gauge | `bucket` | Object count (`x-rgw-object-count`) |
| `s3_bucket_size_bytes` | gauge | `bucket` | Bytes used (`x-rgw-bytes-used`) |
| `s3_bucket_scrape_success` | gauge | `bucket` | `1` on success, `0` on failure |
| `s3_bucket_scrape_duration_seconds` | gauge | `bucket` | Duration of the HEAD request |

The exporter's own `go_*` and `process_*` runtime metrics are served separately
on `/metrics`.

Example output from `/probe?target=example`:

```text
s3_bucket_objects_total{bucket="example"} 42466
s3_bucket_size_bytes{bucket="example"} 753402247971
s3_bucket_scrape_success{bucket="example"} 1
s3_bucket_scrape_duration_seconds{bucket="example"} 0.041
```

## How scraping works

This is a **multi-target exporter**, like `blackbox_exporter`. It scrapes one
bucket per request:

```text
GET /probe?target=<bucket>
```

Prometheus supplies the bucket via the `target` query parameter and drives the
set of buckets through its own service discovery and relabeling — add or remove
buckets by editing Prometheus config alone, and you get a per-bucket `up` metric
for free. Credentials and the endpoint stay configured on the exporter.

## Configuration

All configuration is via environment variables.

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `S3_ENDPOINT` | yes | — | Endpoint URL, e.g. `https://fsn1.your-objectstorage.com` |
| `AWS_ACCESS_KEY_ID` | yes | — | Access key ID |
| `AWS_SECRET_ACCESS_KEY` | yes | — | Secret access key |
| `AWS_REGION` | no | `us-east-1` | Region used for SigV4 signing (Hetzner: `fsn1`, `nbg1`, `hel1`) |
| `LISTEN_ADDRESS` | no | `:8080` | Address the HTTP server binds to |
| `SCRAPE_TIMEOUT` | no | `10s` | Per-request HEAD timeout (Go duration) |

Which buckets to scrape is not exporter config — it comes from Prometheus via
`?target=<bucket>`. Requests use **path-style** addressing
(`<endpoint>/<bucket>`), which every Ceph RGW deployment supports.

## Deployment

### Container image

Multi-arch images (`linux/amd64`, `linux/arm64`) are published to GHCR:

```text
ghcr.io/makerspace-darmstadt/prometheus-s3-exporter:latest
```

```sh
docker run --rm -p 8080:8080 \
  -e S3_ENDPOINT="https://fsn1.your-objectstorage.com" \
  -e AWS_ACCESS_KEY_ID="..." \
  -e AWS_SECRET_ACCESS_KEY="..." \
  -e AWS_REGION="fsn1" \
  ghcr.io/makerspace-darmstadt/prometheus-s3-exporter:latest
```

Image tags: `latest` and `X.Y.Z` for releases, plus `main` and `sha-<commit>`
for the tip of `main`.

### Helm

A chart lives in [`deployments/helm/prometheus-s3-exporter`](deployments/helm/prometheus-s3-exporter).
It deploys the exporter, a `Service`, and — optionally — a Prometheus Operator
`ServiceMonitor` (for the exporter's own runtime metrics) and a `Probe` (for the
per-bucket metrics).

Add the chart repository (published to GitHub Pages by CI) and install:

```sh
helm repo add makerspace-darmstadt https://makerspace-darmstadt.github.io/prometheus-s3-exporter
helm repo update

helm install s3-exporter makerspace-darmstadt/prometheus-s3-exporter \
  --namespace monitoring --create-namespace \
  --set config.endpoint="https://fsn1.your-objectstorage.com" \
  --set config.region="fsn1" \
  --set credentials.accessKey="..." \
  --set credentials.secretKey="..." \
  --set serviceMonitor.enabled=true \
  --set probe.enabled=true \
  --set 'probe.targets={example,backups,media}'
```

Search available versions with `helm search repo makerspace-darmstadt -l`.

For values you tweak often, a values file is cleaner than a stack of `--set`
flags:

```sh
helm install s3-exporter makerspace-darmstadt/prometheus-s3-exporter \
  --namespace monitoring --create-namespace \
  --values my-values.yaml
```

You can also install straight from a checkout of this repo without adding the
repository:

```sh
helm install s3-exporter deployments/helm/prometheus-s3-exporter \
  --namespace monitoring --create-namespace \
  --values my-values.yaml
```

Prefer an existing Secret over inline credentials:

```sh
kubectl -n monitoring create secret generic s3-exporter-creds \
  --from-literal=AWS_ACCESS_KEY_ID=... \
  --from-literal=AWS_SECRET_ACCESS_KEY=...

helm install s3-exporter deployments/helm/prometheus-s3-exporter \
  --namespace monitoring \
  --set credentials.existingSecret=s3-exporter-creds
```

Key values:

| Value | Default | Description |
| --- | --- | --- |
| `image.repository` / `image.tag` | GHCR image / chart `appVersion` | Container image |
| `config.endpoint` / `config.region` | `fsn1` defaults | S3 endpoint and signing region |
| `credentials.accessKey` / `credentials.secretKey` | `""` | Inline credentials (a Secret is created) |
| `credentials.existingSecret` | `""` | Reference an existing Secret instead |
| `serviceMonitor.enabled` | `false` | Scrape the exporter's `/metrics` |
| `probe.enabled` | `false` | Scrape buckets via the `Probe` CRD |
| `probe.targets` | `[]` | Bucket names to scrape |

See [`values.yaml`](deployments/helm/prometheus-s3-exporter/values.yaml) for the
full list.

### docker-compose

A ready-to-edit [`docker-compose.yml`](docker-compose.yml) is included:

```yaml
services:
  prometheus-s3-exporter:
    image: ghcr.io/makerspace-darmstadt/prometheus-s3-exporter:latest
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      S3_ENDPOINT: "https://fsn1.your-objectstorage.com"
      AWS_ACCESS_KEY_ID: "${AWS_ACCESS_KEY_ID}"
      AWS_SECRET_ACCESS_KEY: "${AWS_SECRET_ACCESS_KEY}"
      AWS_REGION: "fsn1"
```

### From source

```sh
go build -o prometheus-s3-exporter ./cmd/prometheus-s3-exporter

export S3_ENDPOINT="https://fsn1.your-objectstorage.com"
export AWS_ACCESS_KEY_ID="..."
export AWS_SECRET_ACCESS_KEY="..."
export AWS_REGION="fsn1"

./prometheus-s3-exporter
```

Then probe a bucket:

```sh
curl -s "localhost:8080/probe?target=example" | grep s3_bucket
```

## Prometheus configuration

### Plain Prometheus

List the buckets under `targets` and let relabeling turn each into a
`?target=<bucket>` probe against the exporter:

```yaml
scrape_configs:
  - job_name: s3-buckets
    metrics_path: /probe
    # HEAD requests are cheap; scraping every minute is plenty for tracking growth.
    scrape_interval: 60s
    static_configs:                     # or file_sd / any service discovery
      - targets:
          - example
          - backups
          - media
    relabel_configs:
      # Move the bucket name into the ?target= query parameter.
      - source_labels: [__address__]
        target_label: __param_target
      # Expose the bucket name as the `instance` label.
      - source_labels: [__param_target]
        target_label: instance
      # Point the actual scrape at the exporter.
      - target_label: __address__
        replacement: prometheus-s3-exporter:8080
```

Each series carries its own `bucket` label, and Prometheus adds a per-probe `up`
metric — so `up == 0` flags an unreachable exporter, while
`s3_bucket_scrape_success == 0` flags a bucket that was reached but failed.

### Prometheus Operator

With the Operator, use the Helm chart's `Probe` support instead of hand-written
relabeling (`--set probe.enabled=true --set 'probe.targets={...}'`).

Useful queries:

```promql
# Bytes used per bucket
s3_bucket_size_bytes

# Daily growth rate (bytes/day)
increase(s3_bucket_size_bytes[1d])

# Alert when a scrape has been failing
s3_bucket_scrape_success == 0
```

## Grafana dashboard

A ready-made dashboard lives in [`grafana/dashboard.json`](grafana/dashboard.json).
It shows total size, object count, daily growth and scrape health across all
buckets, a sortable per-bucket overview table, and per-bucket time series
(repeated via a `bucket` template variable).

Import it via **Dashboards → New → Import** (or `Import JSON`) and pick your
Prometheus data source when prompted — the dashboard references it through a
`Datasource` template variable, so it works against any Prometheus instance
without editing.

## Project layout

Follows the [golang-standards/project-layout](https://github.com/golang-standards/project-layout)
conventions:

```text
.
├── cmd/prometheus-s3-exporter/   # main package (wiring + HTTP server)
├── internal/
│   ├── config/                   # env-var configuration
│   ├── s3/                       # SigV4 signing + HEAD Bucket client, RGW header parsing
│   └── exporter/                 # Prometheus collector + /probe handler
├── deployments/helm/             # Helm chart (Deployment, Service, ServiceMonitor, Probe)
├── .github/workflows/            # CI and container release
├── Dockerfile
└── Taskfile.yml
```

## Development

A [Taskfile](https://taskfile.dev) wraps the common workflows. Run `task` to
list them:

| Task | Description |
| --- | --- |
| `task build` | Compile the local binary into `./.out` |
| `task run` | Build and run (reads `.env` — copy `.env.example`) |
| `task test` / `task test:cover` | Run unit tests |
| `task check` | fmt + vet + test (run before committing) |
| `task release` | Cross-compile binaries for linux/darwin/windows into `./.out/dist` |
| `task docker` | Build the Docker image (version + `latest` tags) |
| `task docker:run` | Run the image with `--env-file .env` |
| `task tidy` / `task clean` | Tidy modules / remove build artifacts |

Build output goes to the git-ignored `./.out` directory. The build stamps the
version (from `git describe`) into `main.version`, logged at startup.

Tests cover RGW header parsing (valid, missing, invalid, negative values),
successful metric generation, the failure path (`scrape_success = 0`), the
`/probe` handler, and that only signed `HEAD` requests are issued (verified
against an `httptest` server):

```sh
go test ./...
```

## How it works internally

The exporter signs requests with **AWS Signature Version 4** using only the Go
standard library (`crypto/hmac` + `crypto/sha256`); the only third-party
dependency is the official Prometheus client. This keeps the binary small and
fully self-contained.

```text
Method:  HEAD
URI:     /<bucket>
Signed:  host;x-amz-content-sha256;x-amz-date
```

Every failure mode is logged and reported via `s3_bucket_scrape_success = 0`:

- authentication failures (403)
- missing bucket (404)
- missing RGW headers on a 2xx response
- network failures / timeouts
- any other non-2xx response

On failure the `objects_total` / `size_bytes` series are simply not emitted for
that scrape, while `scrape_success` and `scrape_duration_seconds` always are.
