# Soak Tools

Simple backend metrics sampler for long-running sessions.

Usage:

```bash
go run ./tools/soak/metrics_sampler.go -base http://localhost:8080 -duration 5h -interval 10s
```

It polls `GET /api/v1/ops/metrics` and prints all collected samples as JSON at the end.
