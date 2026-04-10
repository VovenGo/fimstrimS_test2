# Soak Tools

Simple backend metrics sampler for long-running sessions.

Usage:

```bash
go run ./tools/soak/metrics_sampler -base http://localhost:8080 -duration 5h -interval 10s
```

It polls `GET /api/v1/ops/metrics` and prints all collected samples as JSON at the end.

Room simulation:

```bash
go run ./tools/soak/ws_room_sim -base http://localhost:8080 -clients 10 -duration 30m
```

This creates one room, joins N clients, keeps WS heartbeats alive, and periodically reconnects clients to stress resume/replay paths.

Threshold check:

```bash
go run ./tools/soak/assert_metrics -file soak_metrics.json -min-resumes 1 -min-replay-events 1 -max-replay-gap 500
```
