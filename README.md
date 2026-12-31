# nawwa-k8s

A minimal, zero-dependency Go 1.24 HTTP API built for learning Docker and Kubernetes concepts step by step.

## Endpoints

| Method & Path | Purpose | Kubernetes Concept |
| --- | --- | --- |
| `GET /` | Returns service metadata, `hostname`, version, greeting, and request count | Pod identity, Service load balancing, rolling updates |
| `GET /healthz` | Returns `200` when alive, `503` when unhealthy | `livenessProbe` |
| `POST /healthz/fail` | Marks the process unhealthy so `/healthz` returns `503` | Simulating container restart by kubelet |
| `GET /readyz` | Returns `200` when ready, `503` when not ready | `readinessProbe` / `startupProbe` |
| `POST /readyz/toggle` | Toggles readiness state | Removing a Pod from Service endpoints |
| `GET /config` | Shows active config and masked secret metadata (`secret_configured`, `secret_length`) | `ConfigMap` & `Secret` injection |
| `GET /burn?ms=300` | Runs controlled CPU load (`1`–`10000` ms) | Resource `requests`/`limits` & **HPA** autoscaling |
| `GET /stats` | Returns uptime, total requests, health, and readiness flags | Runtime inspection & observability |

## Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP listen port |
| `APP_VERSION` | `v1.0.0` | Version returned by `/` and `/config` |
| `APP_ENV` | `local` | Environment label |
| `GREETING` | `Hello from nawwa-k8s!` | Custom message returned by `/` and `/config` |
| `API_SECRET` | `""` | Optional secret value (never returned raw) |
| `STARTUP_DELAY_SEC` | `0` | Seconds before `/readyz` turns `200` after start |

## Run & Test Locally

```bash
cd /Users/tharaka/nawwa-k8s
go test -v ./...
go run .
```

Quick checks in another terminal:

```bash
curl -s http://localhost:8080/ | jq
curl -s http://localhost:8080/config
curl -s http://localhost:8080/readyz
curl -s -X POST http://localhost:8080/readyz/toggle
curl -i -s http://localhost:8080/readyz
curl -s "http://localhost:8080/burn?ms=300"
curl -s http://localhost:8080/stats
```

Press `Ctrl+C` in the server terminal to trigger graceful shutdown (`SIGINT`/`SIGTERM`).
