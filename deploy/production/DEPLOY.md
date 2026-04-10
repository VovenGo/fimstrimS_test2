# Production Deploy (fimstrims.vovengo.com)

1. Copy repo to server `/opt/fimstrims`.
2. Create `deploy/production/.env` from `.env.example` and set strong secrets.
3. Start stack:

```bash
docker compose -f deploy/production/docker-compose.yml --env-file deploy/production/.env up -d --build
```

4. Run migration:

```bash
docker compose -f deploy/production/docker-compose.yml --env-file deploy/production/.env exec -T postgres psql -U postgres -d fimstrims -f /migrations/0001_init.sql
```

5. Verify:

```bash
curl -I https://fimstrims.vovengo.com
curl https://fimstrims.vovengo.com/api/v1/ops/metrics
```
