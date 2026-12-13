# Jalur — Booking Tiket Kereta Api

> **Portfolio project** yang mensimulasikan produk booking kereta sungguhan: inventory
> per kursi, hold 15 menit, race condition, pembayaran, e-tiket QR, dan refund.
> Dibangun dengan **Go + Gin**, **PostgreSQL 17**, **Redis/Valkey**, **Xendit**, dan **Next.js**.

![Halaman utama Jalur](docs/screenshots/home-hero.png)

## Kenapa proyek ini

Booking kereta bukan sekadar CRUD. Yang membuatnya menarik (dan mirip kerjaan
developer sungguhan) adalah hal-hal yang tidak kelihatan di UI:

- **Seat-level inventory** — kursi spesifik, per gerbong, per kelas, per jadwal.
- **Race condition nyata** — dua orang menekan kursi yang sama di milidetik yang sama.
- **State machine** — `pending → paid → cancelled`, atau `pending → expired`.
- **Time-based logic** — hold 15 menit, jadwal berulang harian, timezone Indonesia.
- **Duit dan idempotensi** — webhook pembayaran bisa datang dua kali; tiket tidak boleh terbit dua kali.

Fokus proyek ini adalah membuat **satu alur utama benar-benar solid**, bukan sepuluh
fitur setengah jadi:

```
Cari jadwal → pilih kursi → hold 15 menit → bayar → e-tiket QR
```

## Fitur

| Area | Yang sudah jalan |
|---|---|
| Pencarian | Rute asal/tujuan, 7 hari ke depan, filter kelas (eksekutif/bisnis/ekonomi), urutkan harga/durasi |
| Seat map | Denah gerbong interaktif (2-2 eksekutif/bisnis, 2-3 ekonomi), lorong, status available/held/booked |
| Hold kursi | Kunci 15 menit, countdown real-time, rilis otomatis oleh reaper, reclaim hold kedaluwarsa |
| Auth | Register, login JWT, halaman pesanan per akun |
| Pembayaran | Xendit sandbox (invoice + callback), plus **mock mode** agar demo bisa jalan offline |
| Idempotensi | Callback dobel aman; replay tidak menerbitkan tiket kedua |
| E-tiket | Kode unik, QR PNG dari server, halaman tiket yang bisa dicetak/disimpan PDF |
| Pembatalan | Hold dibatalkan → kursi rilis; pesanan lunas → refund + tiket dinonaktifkan |
| Engineering | Row lock PostgreSQL, Redis NX gate, reaper, rate limit, structured logging, graceful shutdown |
| Testing | 100 request paralel, fallback Redis mati, expiry, webhook dobel, amount mismatch, late payment refund |

## Lihat aplikasinya

| Pencarian & filter | Seat map interaktif |
|---|---|
| ![Hasil pencarian](docs/screenshots/search-results.png) | ![Seat map](docs/screenshots/seat-map.png) |

| Pembayaran + countdown | E-tiket QR |
|---|---|
| ![Pembayaran](docs/screenshots/payment.png) | ![E-tiket](docs/screenshots/ticket.png) |

| Rute populer | Pesanan saya |
|---|---|
| ![Rute populer](docs/screenshots/home-routes.png) | ![Pesanan](docs/screenshots/orders.png) |

| Halaman engineering | Mobile |
|---|---|
| ![Engineering](docs/screenshots/engineering.png) | ![Mobile](docs/screenshots/mobile-home.png) |

Semua tangkapan layar (termasuk login dan seat map mobile) ada di
[`docs/screenshots`](docs/screenshots).

## Stack & arsitektur

```mermaid
flowchart LR
    Web["Next.js App Router<br/>Vercel"] -->|REST /api/v1| API["Go + Gin API<br/>Railway"]
    API -->|pgx / SQL| PG[("PostgreSQL 17<br/>Neon · source of truth")]
    API -->|go-redis / Lua| Redis[("Redis 7 / Aiven Valkey<br/>seat gate + TTL")]
    API -->|Invoice API| Xendit["Xendit sandbox"]
    Xendit -->|"webhook PAID"| API
    Reaper["Seat reaper<br/>tiap 30 detik"] --> PG
    Reaper --> Redis
```

Prinsip utamanya: **PostgreSQL adalah satu-satunya sumber kebenaran.** Redis hanya
mempercepat penolakan permintaan yang jelas-jelas bertabrakan. Kalau Redis mati,
booking tetap konsisten lewat row lock — dan hal ini punya test tersendiri.

## Bagaimana double booking dicegah

### 1. Redis gate (fast path)

Satu Lua script mencoba mengunci semua kursi sekaligus. Atomic dan all-or-nothing,
jadi tidak ada hold "setengah jadi":

```lua
for i = 1, #KEYS do
  if redis.call('EXISTS', KEYS[i]) == 1 then return 0 end
end
for i = 1, #KEYS do
  redis.call('SET', KEYS[i], ARGV[1], 'PX', ARGV[2])
end
return 1
```

### 2. PostgreSQL row lock (source of truth)

```sql
BEGIN;
SELECT status, hold_expires_at, booking_id
FROM schedule_seats
WHERE schedule_id = $1 AND seat_id = $2
FOR UPDATE;          -- permintaan lain menunggu di sini

-- masih tersedia? ubah ke held dan hubungkan ke booking
UPDATE schedule_seats
SET status = 'held', hold_expires_at = now() + interval '15 minutes', booking_id = $3
WHERE id = $4;
COMMIT;
```

Kalau transaksi kedua melihat `held` yang masih aktif, ia mengembalikan
`409 SEAT_TAKEN`. `UNIQUE(schedule_id, seat_id)` menjadi jaring pengaman terakhir.

### 3. Reaper (self-healing)

Setiap 30 detik worker mencari booking `pending` yang `expires_at`-nya lewat,
mengembalikan kursi ke `available`, dan menghapus kunci Redis. Update-nya bersyarat
(`WHERE status = 'pending'`), jadi aman walau ada beberapa replika API. Hold yang
kedaluwarsa juga bisa direbut kembali secara lazy saat ada yang mencoba memesan
kursi itu sebelum reaper sempat berjalan.

### Bukti, bukan klaim

`backend/cmd/loadtest` menembak satu kursi yang sama dengan 100 request HTTP paralel:

```text
201 Created (winner) : 1
409 Conflict         : 99
other responses      : 0

latency: p50=120.8ms p95=130.5ms max=132.2ms
RESULT: PASS — exactly 1 of 100 concurrent requests got the seat.
```

Output lengkap ada di [`docs/concurrency-proof.txt`](docs/concurrency-proof.txt) dan
[`docs/test-output.txt`](docs/test-output.txt).
Test integrasi yang sama dijalankan di database sungguhan:

- `TestConcurrentHoldExactlyOneWinner` — 100 goroutine, tepat 1 sukses, 99 `SEAT_TAKEN`,
  dan hanya 1 baris booking yang tersimpan.
- `TestConcurrentHoldWithoutRedis` — Redis dimatikan total, 50 racer tetap menghasilkan
  tepat 1 pemenang (membuktikan row lock cukup tanpa cache).
- `TestStaleRedisLockIsReconciled` — kunci Redis yang tertinggal dari request yang mati
  dicek ulang ke database; kursi yang masih tersedia tidak ikut terkunci 15 menit.
  Kunci yang masih "fresh" (transaksi sedang berjalan) tetap ditolak cepat lewat Redis.
- `TestExpiryReleasesSeat` — TTL 400 ms, reaper melepas kursi, penumpang kedua bisa memesan.
- `TestWebhookIsIdempotent` — 25 callback identik paralel → satu tiket, satu event.
- `TestLatePaymentIsRefunded` — bayar setelah hold lepas → tidak ada tiket, dana direfund.
- `TestWebhookRejectsAmountMismatch` — nominal tidak cocok tidak menyelesaikan pesanan.
- `TestMaskIDNumber` — nomor identitas penumpang tidak pernah tampil utuh di endpoint
  tiket publik.

Baca detail keputusannya di [ADR 0001](docs/adr/0001-seat-hold.md).

## Pembayaran yang tidak bisa "dobel"

Webhook Xendit diverifikasi (`x-callback-token`, constant-time), dicatat, dan
diproses **dalam satu transaksi** bersama perubahan status:

```sql
INSERT INTO webhook_events (provider, event_key, payload)
VALUES ('xendit', $1, $2)
ON CONFLICT (provider, event_key) DO NOTHING;  -- 0 rows = duplicate, stop
```

Yang ikut dijaga:

- `provider_ref` unik → satu invoice tidak bisa menempel ke dua booking.
- Partial unique index → satu booking hanya punya satu invoice aktif.
- Amount harus sama dengan total booking.
- Callback duplikat mengembalikan `200` dan tidak mengubah apa pun.
- Pembayaran yang datang setelah kursi dilepas **tidak menerbitkan tiket**; uang dicatat
  lalu direfund, sehingga tidak ada dua orang memegang kursi yang sama.

Detail lengkap: [ADR 0002](docs/adr/0002-payment-webhook-idempotency.md) dan
[ADR 0003](docs/adr/0003-payment-provider-abstraction.md).

## Menjalankan di lokal

Prasyarat: Docker, Go 1.27+, Node.js 20+ (dites di Node 24), npm.

```bash
git clone <repo-url> jalur && cd jalur

# 1. Infrastruktur
docker compose up -d postgres redis

# 2. API (migrasi + seed otomatis saat boot)
cp backend/.env.example backend/.env
cd backend && go run ./cmd/api
```

Di terminal lain:

```bash
cd frontend
npm install
npm run dev
```

Buka <http://localhost:3000>. API berjalan di <http://localhost:8080>, health check di
`/healthz` dan `/readyz`.

Atau pakai Makefile:

```bash
make up        # postgres + redis
make api       # API :8080
make web       # Next.js :3000
make seed      # opsional: seed ulang + tambah jadwal 7 hari
```

### Jalankan semuanya dengan Docker

Kalau ingin API + web + database + cache dalam container sekaligus:

```bash
docker compose -f docker-compose.full.yml up --build
# atau
make docker-up
```

Lalu buka <http://localhost:3000>. Stack akan membuat database sendiri di volume
`jalur-booking-full_pgdata_full`, menjalankan migrasi, dan mengisi data demo.
Perintah lain:

```bash
make docker-logs    # lihat log semua service
make docker-down    # hentikan stack (data tetap tersimpan)
make docker-reset   # hentikan + hapus volume database (destruktif)
```

Port dan secret bisa diubah dengan menyalin `.env.docker.example` menjadi `.env`
sebelum menjalankan compose, misalnya `API_PORT=8081 WEB_PORT=3001`.

Image yang dibangun:

- `backend/Dockerfile` — multi-stage Go build, binary statis, user non-root,
  healthcheck `/healthz`.
- `frontend/Dockerfile` — Next.js standalone output, user non-root, healthcheck
  `/healthz`.

Untuk development harian tetap gunakan `make up && make api` + `make web` agar
hot reload tetap jalan.

### Akun demo

| Akun | Password | Kegunaan |
|---|---|---|
| `demo@jalur.id` | `demo1234` | Akun utama untuk mencoba alur booking |
| `loadtest@jalur.id` | `loadtest1234` | Akun isolasi untuk load test |

Seed membuat 10 stasiun, 12 kereta, 24 keberangkatan/hari selama 7 hari, dan beberapa
kursi yang sudah terisi agar seat map terlihat realistis. Seed idempotent — aman
dijalankan berulang dan otomatis memperpanjang jendela jadwal.

### Mode pembayaran

Default `PAYMENT_PROVIDER=mock`: halaman pembayaran menampilkan tombol
**"Simulasikan pembayaran berhasil"** yang menjalankan jalur settlement yang sama
dengan webhook, tanpa perlu akun Xendit. Untuk invoice sandbox sungguhan, isi
kredensial lalu ubah:

```bash
PAYMENT_PROVIDER=xendit
XENDIT_SECRET_KEY=xnd_development_...
XENDIT_CALLBACK_TOKEN=<token rahasia>
```

Callback URL: `https://<api-host>/api/v1/webhooks/xendit`. Panduan lengkap di
[`docs/DEPLOY.md`](docs/DEPLOY.md).

## Menjalankan bukti konkurensi

Rate limit per-IP sengaja dinaikkan untuk load test (semua request datang dari satu host):

```bash
# Terminal 1
cd backend
RATE_LIMIT_BOOKING_PER_MIN=100000 RATE_LIMIT_BOOKING_BURST=100000 \
RATE_LIMIT_AUTH_PER_MIN=100000 RATE_LIMIT_AUTH_BURST=100000 \
go run ./cmd/api

# Terminal 2
cd backend
go run ./cmd/loadtest -concurrency 100
```

Skrip akan login sebagai `loadtest@jalur.id`, mencari jadwal, memilih satu kursi,
menembak N request paralel, mencetak distribusi status + latency, dan gagal dengan
exit code 1 bila pemenangnya bukan tepat satu. Pemenang dibatalkan lagi di akhir
agar kursi kembali ke inventory.

## Testing

Test integrasi berjalan di database khusus (`train_booking_test`) dan Redis lokal.
Test di-skip otomatis bila `TEST_DATABASE_URL` tidak di-set. Helper test menolak
menjalankan `TRUNCATE` pada database yang namanya tidak mengandung `"test"`.

```bash
docker compose up -d postgres redis

# database test dibuat oleh infra/postgres/init saat volume pertama kali dibuat
cd backend
TEST_DATABASE_URL='postgres://app:secret@localhost:5432/train_booking_test?sslmode=disable' \
TEST_REDIS_URL='redis://localhost:6379' \
go test ./internal/booking/... ./internal/payment/... -count=1 -p 1 -v
```

Atau `make test-integration`. Test unit/kompilasi: `make test`.

Contoh hasil:

```text
--- PASS: TestConcurrentHoldExactlyOneWinner (0.37s)
--- PASS: TestConcurrentHoldWithoutRedis (0.43s)
--- PASS: TestExpiryReleasesSeat (0.61s)
--- PASS: TestStaleRedisLockIsReconciled (0.04s)
--- PASS: TestDoubleBookingWhenHoldExpiredLazily (0.46s)
--- PASS: TestWebhookIsIdempotent (0.33s)
--- PASS: TestWebhookRejectsInvalidToken (0.00s)
--- PASS: TestWebhookRejectsAmountMismatch (0.07s)
--- PASS: TestLatePaymentIsRefunded (0.69s)
--- PASS: TestMaskIDNumber (0.00s)
PASS
```

`-p 1` menjalankan paket test secara serial karena seluruh integration test memakai
satu database test yang sama. CI (GitHub Actions) menjalankan build + seluruh test
integrasi + type-check/build frontend, plus build kedua image Docker pada setiap
push/PR. Lihat [`.github/workflows/ci.yml`](.github/workflows/ci.yml).

## Struktur repo

```text
.
├── backend/
│   ├── cmd/
│   │   ├── api/          # entrypoint HTTP server
│   │   ├── seed/         # migrasi + seed data demo
│   │   └── loadtest/     # bukti konkurensi lewat HTTP
│   ├── internal/
│   │   ├── auth/         # JWT, register/login, middleware
│   │   ├── schedule/     # pencarian jadwal + seat map
│   │   ├── booking/      # hold, state machine, cancel, expiry
│   │   ├── payment/      # provider mock/Xendit, webhook idempoten
│   │   ├── ticket/       # e-tiket + QR PNG
│   │   ├── worker/       # reaper hold
│   │   ├── station/
│   │   ├── seed/
│   │   ├── testutil/     # database test + fixture
│   │   └── shared/       # config, database, cache, middleware, httpx
│   ├── migrations/       # SQL versioned, di-embed ke binary
│   └── Dockerfile
├── frontend/
│   ├── app/              # App Router: home, search, seat, payment, ticket, orders, auth
│   ├── components/       # seat map, countdown, form, nav, dsb.
│   ├── lib/              # API client, tipe, format, auth, hooks
│   └── Dockerfile
├── docs/
│   ├── adr/              # architecture decision records
│   ├── screenshots/
│   ├── API.md
│   ├── DEPLOY.md
│   └── concurrency-proof.txt
├── docker-compose.yml
├── docker-compose.full.yml
└── Makefile
```

## Endpoint utama

| Method | Path | Auth | Keterangan |
|---|---|---|---|
| POST | `/api/v1/auth/register` | — | Daftar |
| POST | `/api/v1/auth/login` | — | Login |
| GET | `/api/v1/stations` | — | Daftar stasiun |
| GET | `/api/v1/schedules` | — | Cari jadwal |
| GET | `/api/v1/schedules/:id/seats` | — | Seat map + inventory |
| POST | `/api/v1/bookings` | JWT | Hold kursi + buat booking |
| GET | `/api/v1/bookings` | JWT | Riwayat pesanan |
| POST | `/api/v1/bookings/:id/pay` | JWT | Buat/reuse invoice |
| POST | `/api/v1/bookings/:id/cancel` | JWT | Batal / refund |
| POST | `/api/v1/webhooks/xendit` | callback token | Settlement idempoten |
| GET | `/api/v1/tickets/:code` | — | E-tiket |
| GET | `/api/v1/tickets/:code/qr.png` | — | QR PNG |

Referensi lengkap dengan contoh request/response: [`docs/API.md`](docs/API.md).

## Keputusan teknis

- [ADR 0001 — Seat hold: PostgreSQL row lock + Redis gate](docs/adr/0001-seat-hold.md)
- [ADR 0002 — Payment webhooks: exactly-once effects](docs/adr/0002-payment-webhook-idempotency.md)
- [ADR 0003 — Payment provider abstraction & offline demo mode](docs/adr/0003-payment-provider-abstraction.md)

Beberapa keputusan sadar lainnya:

- **Hold = booking pending**, bukan tabel `holds` terpisah, supaya expiry, bayar,
  batal, dan refund memakai satu state machine.
- **Satu kursi per pesanan** untuk MVP. Skema `passengers` sudah siap untuk
  multi-penumpang, tetapi UI dan validasi sengaja dibatasi agar alur utama benar.
- **Countdown tidak dimulai di seat map**, tetapi setelah booking dibuat. Dengan
  begitu hold hanya berjalan ketika kursi benar-benar dikunci untuk user tersebut.
- **Rate limit in-memory per-IP** cukup untuk satu replika; proteksi skala besar
  sebaiknya dipindah ke edge (Vercel/Railway). Saat API berada di belakang proxy,
  set `TRUSTED_PROXIES` agar limit memakai IP pengguna, bukan IP proxy.
- Seed membuat jadwal **7 hari ke depan**. Untuk demo yang hidup lebih lama,
  jalankan `make seed` secara terjadwal (cron harian) agar jendela jadwal terus
  bergeser. Ini belum menjadi worker otomatis di dalam API.

## Deployment

Panduan langkah demi langkah untuk Neon, Aiven Valkey, Railway, Vercel, dan Xendit
ada di [`docs/DEPLOY.md`](docs/DEPLOY.md). Ada juga cara menjalankan semua service
via Docker:

```bash
docker compose -f docker-compose.full.yml up --build
```

## Keterbatasan / roadmap

- Multi-penumpang per booking, pemilihan kursi berkelompok, dan reschedule belum ada.
- Belum ada admin panel; data master dikelola lewat seed script.
- Integrasi refund Xendit perlu diverifikasi ulang terhadap API production sebelum
  dipakai untuk uang sungguhan. Refund yang gagal karena provider down harus
  direkonsiliasi manual.
- Rate limiter masih in-memory dan mengasumsikan satu replika API.
- Belum ada E2E browser test otomatis; screenshot dibuat manual dengan Playwright.

## Lisensi

MIT — lihat [LICENSE](LICENSE).
