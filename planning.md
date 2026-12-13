# 🚂 Sistem Booking/Reservasi Kereta Api — Rencana Proyek

> Portfolio project dengan tech stack **Golang (Gin) + Next.js**.
> Fokus: mensimulasikan kerjaan developer nyata — membangun produk dengan problem domain kompleks (inventory, concurrency, transaksi, payment).

---

## 1. Problem Domain & Kenapa Kereta Api

### Kenapa kereta api (bukan booking lain)?
- **Seat-level inventory** — kursi spesifik per gerbong, per kelas, per jadwal
- **Race condition nyata** — 2 orang rebutan kursi yang sama di detik yang sama
- **State machine kompleks** — jadwal → pilih kursi → hold → bayar → issued → (cancel/refund)
- **Time-based logic** — hold expiry, jadwal berulang harian, timezone
- **Relatable** — recruiter langsung ngerti "oh ini kayak KAI Access"

### Kenapa ini "mirip kerjaan developer beneran"
Bukan bikin tools (Jira/Kong/Grafana), tapi bikin **produk** yang ngerjain problem nyata: inventory, transaksi, concurrency, integrasi payment. Skill transferable ke e-commerce, ticketing, booking apapun.

---

## 2. Scope MVP

> **Prinsip: 1 alur utama yang solid > 10 fitur setengah jadi**

**Alur utama yang harus jalan sempurna:**
```
Cari jadwal → pilih kursi → hold kursi (15 menit) → bayar → tiket terbit
```

**Fitur MVP:**
- ✅ Master data: stasiun, kereta, gerbong, kursi, jadwal (rute + waktu)
- ✅ Search jadwal (asal, tujuan, tanggal)
- ✅ Seat map interaktif (liat kursi available/terisi)
- ✅ Seat hold dengan expiry (15 menit) ← **challenge utama**
- ✅ Booking + integrasi payment (Xendit sandbox)
- ✅ E-ticket (QR code)
- ✅ Cancel/refund sederhana
- ✅ Auth user (register, login, riwayat pesanan)

**Skip dulu (fase 2):**
- ❌ Multi-passenger per booking (1 booking = 1 penumpang dulu)
- ❌ Kursi berkelompok (family seat)
- ❌ Promo/voucher
- ❌ Reschedule
- ❌ Admin panel lengkap (cukup seed data via script)

---

## 3. Tech Stack & Arsitektur

### Stack

| Layer | Local (dev) | Deployment (prod) | Alasan |
|-------|-------------|-------------------|--------|
| **Backend** | Go + **Gin** | Go + **Gin** | Ringan, concurrency bagus, ekosistem middleware lengkap |
| **DB** | **PostgreSQL 17 Alpine** (Docker) | **Neon** | Butuh transaction & row locking; Neon serverless-friendly |
| **Cache/Lock** | **Redis 7 Alpine** (Docker) | **Aiven Valkey** | Valkey = fork Redis open-source, Aiven support managed |
| **Frontend** | Next.js (App Router) | Vercel | SSR buat SEO halaman jadwal, UI interaktif |
| **Payment** | **Xendit sandbox** | **Xendit sandbox** | Realistis, gratis di sandbox, populer di Indonesia |
| **Deploy Backend** | — | Railway | Murah/gratis |

> **Catatan Valkey:** Aiven Valkey adalah managed service yang kompatibel Redis 7 protocol. Client Go (`go-redis`) jalan tanpa perubahan — cukup ganti `REDIS_URL` di env. Good pick karena open-source & biaya lebih murah dari Redis managed.

### Arsitektur (high-level)

```
┌─────────────┐      ┌──────────────┐      ┌────────────┐
│  Next.js    │─────▶│   Go API     │─────▶│  PostgreSQL│
│  (Vercel)   │      │ (Gin, Fly.io)│      │  (Neon)    │
└─────────────┘      └──────┬───────┘      └────────────┘
                            │
                     ┌──────▼───────┐
                     │ Aiven Valkey │  ← seat hold + lock
                     │ (Redis-compat)│
                     └──────────────┘
                            │
                     ┌──────▼───────┐
                     │   Xendit     │  ← payment webhook
                     └──────────────┘
```

**Poin penting:** Valkey/Redis **bukan** source of truth. Source of truth tetap PostgreSQL. Valkey cuma buat **hold sementara** + **lock** biar cepat. Kalau Valkey mati, sistem tetap konsisten (fallback ke DB).

---

## 4. Skema Database (inti)

```sql
-- Master
stations        (id, code, name, city)
trains          (id, code, name, class)
coaches         (id, train_id, code, class)        -- gerbong
seats           (id, coach_id, number, row, col)   -- kursi fisik

-- Jadwal
schedules       (id, train_id, origin_id, destination_id,
                 departure_at, arrival_at, price)

-- Inventory per jadwal (PENTING)
schedule_seats  (id, schedule_id, seat_id, status,
                 booked_by, hold_expires_at)
                 -- status: available | held | booked
                 -- UNIQUE(schedule_id, seat_id)

-- Transaksi
bookings        (id, user_id, schedule_id, status,
                 total_price, expires_at, created_at)
                 -- status: pending | paid | cancelled | expired
passengers      (id, booking_id, seat_id, name, id_number)
payments        (id, booking_id, provider, provider_ref,
                 amount, status, paid_at)
                 -- provider: 'xendit'
                 -- provider_ref: invoice_id Xendit
tickets         (id, booking_id, qr_code, issued_at)
```

**Kunci:** tabel `schedule_seats` adalah jantung sistem. Setiap kursi **per jadwal** punya baris sendiri. Ini yang bikin race condition bisa diselesaikan dengan row lock.

---

## 5. 🎯 Tantangan Teknis Utama: Seat Hold

Ini bagian yang **wajib dikerjakan bener** — karena inilah yang recruiter senior bakal tanya.

### Masalah
2 user klik kursi yang sama di milidetik yang sama. Siapa yang menang?

### Solusi berlapis (defense in depth)

**Layer 1 — DB row lock (source of truth)**

```sql
BEGIN;
SELECT * FROM schedule_seats
 WHERE schedule_id = $1 AND seat_id = $2
 FOR UPDATE;  -- lock baris ini

-- cek status masih 'available'
UPDATE schedule_seats
   SET status = 'held', hold_expires_at = now() + interval '15 min'
 WHERE id = $3 AND status = 'available';
COMMIT;
```

Kalau 0 rows updated → berarti udah diambil orang → return `409 Conflict`.

**Layer 2 — Valkey/Redis TTL (expiry otomatis + cegah request nyangkut)**

```
SET seat:{schedule}:{seat} "user:{id}" NX EX 900
```

`NX` = only set if not exist → atomik. Kalau gagal, kursi udah di-hold.

**Layer 3 — Background job (releaser)**

Cron tiap 1 menit: cari `schedule_seats` dengan `status='held' AND hold_expires_at < now()` → balikin ke `available`, hapus Valkey key.

### Yang ditunjukkan di README
- **Load test**: 100 concurrent user rebutan 1 kursi → tepat 1 yang berhasil, 99 dapat `409`. Lampirkan screenshot hasil `k6`/`hey`.
- **Graceful expiry**: kalau user nggak bayar 15 menit, kursi balik available otomatis.

> Ini yang bikin project beda dari "booking app tutorial". Banyak yang bikin booking app, **sedikit yang bisa jelasin cara aman dari double booking**.

---

## 6. Roadmap Implementasi (4 minggu)

### Minggu 1 — Fondasi
- Setup repo (monorepo: `backend/`, `frontend/`)
- `docker-compose.yml`: **postgres:17-alpine** + **redis:7-alpine**
- Setup koneksi: `pgx` untuk Postgres, `go-redis` untuk Redis/Valkey
- Migrasi DB + seed data (stasiun, kereta, jadwal 7 hari ke depan)
- Gin router + middleware dasar (logger, recovery, CORS)
- Endpoint: `GET /schedules`, `GET /schedules/:id/seats`
- Next.js: halaman search + hasil pencarian
- **Deliverable**: bisa cari jadwal & liat kursi (read-only)

### Minggu 2 — Core Booking (bagian tersulit)
- Seat hold endpoint + row lock + Redis NX
- Booking creation + expiry logic
- Background job releaser
- Load test concurrency ← **jangan skip**
- Next.js: seat map interaktif + countdown hold
- **Deliverable**: hold kursi berfungsi, aman dari double booking (terbukti via test)

### Minggu 3 — Payment & Ticket (Xendit)
- Integrasi **Xendit sandbox**: create invoice (`POST /v2/invoices`)
- Webhook handler Xendit — **wajib verifikasi `x-callback-token`** + idempotent
- Simpan `xendit_invoice_id` di tabel `payments`
- Generate QR e-ticket
- Cancel + refund (Xendit refund API)
- Auth (JWT) + halaman riwayat pesanan
- **Deliverable**: alur end-to-end jalan: cari → hold → bayar → tiket

### Minggu 4 — Polish & Deploy
- Error handling, loading state, empty state
- Setup Neon (prod DB) + Aiven Valkey (prod cache) + Fly.io/Railway
- Migrasi env config: `DATABASE_URL` → Neon, `REDIS_URL` → Aiven Valkey
- Deploy frontend ke Vercel
- README + architecture diagram + ADR
- **Deliverable**: live demo + repo rapi

---

## 7. Fitur "Pembeda"

Pilih 1-2 aja, jangan semua:

1. **Concurrency proof** — load test + penjelasan di README (paling wajib, paling murah)
2. **Hold countdown realtime** — WebSocket/SSE biar user liat sisa waktu hold
3. **Idempotent payment webhook** — handle webhook dobel dari Xendit (real problem!)
4. **Seat map visual beneran** — gerbong dengan layout kursi 2-2, gang, dsb
5. **Analytics sederhana** — "rute terpopuler minggu ini" (query agregasi)

> Rekomendasi: ambil **#1 + #3**.

---

## 8. Struktur Folder (Go + Gin)

```
backend/
├── cmd/api/main.go
├── internal/
│   ├── station/       # handler, service, repo
│   ├── schedule/
│   ├── seat/          # ← logika hold + lock di sini
│   ├── booking/
│   ├── payment/       # xendit client + webhook handler
│   ├── ticket/
│   └── shared/
│       ├── database/  # pgx pool
│       ├── cache/     # go-redis (Valkey-compatible)
│       ├── middleware/
│       └── config/
├── migrations/
├── docker-compose.yml   # postgres:17-alpine + redis:7-alpine
└── Dockerfile
```

### Contoh `docker-compose.yml`

```yaml
services:
  postgres:
    image: postgres:17-alpine
    environment:
      POSTGRES_USER: app
      POSTGRES_PASSWORD: secret
      POSTGRES_DB: train_booking
    ports:
      - "5432:5432"
    volumes:
      - pgdata:/var/lib/postgresql/data

  redis:
    image: redis:7-alpine
    ports:
      - "6379:6379"

volumes:
  pgdata:
```

### Env config (local vs prod)

```bash
# Local
DATABASE_URL=postgres://app:secret@localhost:5432/train_booking?sslmode=disable
REDIS_URL=redis://localhost:6379
XENDIT_SECRET_KEY=xnd_development_...
XENDIT_CALLBACK_TOKEN=...

# Prod
DATABASE_URL=postgres://...@ep-xxx.neon.tech/train_booking?sslmode=require
REDIS_URL=rediss://default:...@xxx.aivencloud.com:PORT
XENDIT_SECRET_KEY=xnd_development_...
XENDIT_CALLBACK_TOKEN=...
```

> **Catatan:** Neon & Aiven wajib TLS. Pastikan `sslmode=require` di Neon dan `rediss://` (double-s) untuk Aiven. `go-redis` otomatis handle `rediss://`.

---

## 9. Pertanyaan Recruiter (siapin jawabannya)

1. **"Gimana cegah 2 orang pesan kursi yang sama?"** → row lock + Redis NX + test concurrency
2. **"Kalau Valkey/Redis mati gimana?"** → DB tetap source of truth, hold fallback ke DB
3. **"Kenapa Go + Gin?"** → concurrency ringan, Gin kasih middleware chain & routing cepat, ekosistem mature
4. **"Kenapa Next.js?"** → SSR buat halaman jadwal (SEO), UI seat map interaktif
5. **"Gimana handle webhook payment dobel?"** → idempotency key + verifikasi callback token + cek status sebelum proses
6. **"Kenapa Valkey bukan Redis?"** → Valkey open-source fork, Aiven managed lebih murah, protocol kompatibel 100%

---
