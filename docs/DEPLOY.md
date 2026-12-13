# Deploying Jalur

The reference deployment is:

| Layer | Provider | Notes |
|---|---|---|
| API | Railway (Docker) | `backend/Dockerfile`, container port `8080` |
| Database | Neon Postgres 17 | TLS required (`sslmode=require`) |
| Cache/locks | Aiven Valkey | Redis-compatible, TLS (`rediss://`) |
| Web | Vercel | Next.js standalone build |
| Payments | Xendit sandbox | Invoice API + callback token |

Everything below is optional for local evaluation: `docker compose up -d postgres redis`
plus `make api` and `make web` is enough.

## 1. Provision the data stores

### Neon

1. Create a project and a database, e.g. `train_booking`.
2. Copy the **pooled** connection string and append `sslmode=require`.
3. Store it as `DATABASE_URL`.

```bash
DATABASE_URL=postgres://USER:PASSWORD@ep-xxx-pooler.region.aws.neon.tech/train_booking?sslmode=require
```

The API creates its schema on boot when `AUTO_MIGRATE=true`. You can also run the
one-off seed job against Neon:

```bash
cd backend
DATABASE_URL="postgres://…" go run ./cmd/seed
```

Demo occupancy is optional and should normally be disabled in production:
`SEED_DEMO_OCCUPANCY=false` and `AUTO_SEED=false` after the initial seed.

### Aiven Valkey

1. Create a Valkey service (free tier is enough for a demo).
2. Copy the service URI and use `rediss://` (double `s`) so `go-redis` negotiates
   TLS:

```bash
REDIS_URL=rediss://default:PASSWORD@valkey-xxx.aivencloud.com:12345
```

Redis is an optimisation, not a dependency: if it becomes unreachable the API
keeps accepting bookings through the Postgres row lock and logs a warning.

## 2. Deploy the API to Railway

1. New project → Deploy from repo.
2. Set the Dockerfile path to `backend/Dockerfile` (build context = repository root).
3. Add the environment variables:

```bash
APP_ENV=production
PORT=8080
APP_TIMEZONE=Asia/Jakarta
DATABASE_URL=postgres://…neon…?sslmode=require
REDIS_URL=rediss://…
JWT_SECRET=<openssl rand -base64 48>
JWT_TTL=24h
HOLD_TTL=15m
REAPER_INTERVAL=30s
CORS_ORIGINS=https://your-app.vercel.app
# Only needed when a platform proxy terminates TLS. Use the narrowest CIDRs you can.
TRUSTED_PROXIES=0.0.0.0/0
AUTO_MIGRATE=true
AUTO_SEED=false
SEED_DEMO_OCCUPANCY=false
PAYMENT_PROVIDER=xendit
XENDIT_SECRET_KEY=xnd_development_…
XENDIT_CALLBACK_TOKEN=<random long token>
XENDIT_BASE_URL=https://api.xendit.co
PUBLIC_API_URL=https://your-api.up.railway.app
PUBLIC_WEB_URL=https://your-app.vercel.app
```

4. **Schedule window:** the seed creates departures for the next 7 days. Schedule
   `make seed` (or the `seed` command) daily, or run a cron job against the API
   image, otherwise the schedule list empties after a week. At minimum, redeploy
   the API periodically; `AUTO_SEED=true` reseeds on boot.
5. Health check path: `/healthz`. The API refuses to start in production with the
   example JWT secret, and refuses the example callback token when Xendit is enabled.

> The QR code URL and Xendit redirect URLs are built from `PUBLIC_API_URL` and
> `PUBLIC_WEB_URL`, so they must be the public HTTPS origins, without a trailing
> slash.

## 3. Deploy the web app to Vercel

1. New project → import the repo → **Root Directory** `frontend`.
2. Framework preset: Next.js. Build command `npm run build`.
3. Environment variables:

```bash
NEXT_PUBLIC_API_URL=https://your-api.up.railway.app/api/v1
NEXT_PUBLIC_SITE_URL=https://your-app.vercel.app
```

4. Add the Vercel domain to the API's `CORS_ORIGINS`, then redeploy the API.
5. QR images are served by the API (`/api/v1/tickets/:code/qr.png`); no Next.js
   image-domain configuration is required because the ticket page uses a plain
   `<img>`.

## 4. Configure Xendit

1. In the Xendit dashboard create an API key (development/sandbox).
2. Set `XENDIT_SECRET_KEY` and choose a strong `XENDIT_CALLBACK_TOKEN`.
3. Register the invoice callback URL:

```text
https://your-api.up.railway.app/api/v1/webhooks/xendit
```

Use Xendit's **callback simulator** to send a `PAID` invoice callback. The
handler validates the `x-callback-token` header, deduplicates on
`invoice_id + status`, validates the amount, and issues the ticket exactly once.
Sending the same callback several times must return `"duplicate": true` and must
not create another ticket.

4. Refunds use `POST /refunds` with `invoice_id` and an idempotency key. Verify the
   current Xendit refund API contract in their docs before production use.

## 5. Alternative: one-command stack

```bash
docker compose -f docker-compose.full.yml up --build
```

This builds the API and web images, starts Postgres + Redis, waits for health
checks, runs migrations and seeds demo data, and serves the app on
<http://localhost:3000>. It is the fastest way to verify the Dockerfiles; the
default `docker-compose.yml` is intended for day-to-day development with hot
reload. Host ports and secrets can be overridden with a root `.env` file based on
`.env.docker.example`.

## 6. Post-deploy checklist

- [ ] `GET /healthz` and `GET /readyz` return 200.
- [ ] `GET /api/v1/schedules?origin=GMR&destination=BDG` returns seeded trips.
- [ ] Register an account, create a booking, and confirm the seat becomes `held`.
- [ ] Pay (Xendit sandbox or mock) and confirm the e-ticket appears.
- [ ] Replay the callback: ticket count stays at one.
- [ ] Wait for the hold TTL and confirm the seat returns to inventory.
- [ ] Verify CORS from the Vercel domain.
- [ ] Confirm `JWT_SECRET`, callback token, and Xendit key are not the example values.
- [ ] Set `AUTO_SEED=false` / `SEED_DEMO_OCCUPANCY=false` after the initial seed.
