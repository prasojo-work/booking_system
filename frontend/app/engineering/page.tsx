import type { Metadata } from "next";
import Link from "next/link";

import {
  ArrowRightIcon,
  CheckCircleIcon,
  ClockIcon,
  DatabaseIcon,
  LockIcon,
  QrIcon,
  ShieldIcon,
  SparkleIcon,
  TicketIcon,
  TrainIcon,
} from "@/components/icons";
import { BrandMark } from "@/components/logo";

export const metadata: Metadata = {
  title: "Cara kerja",
  description:
    "Bagaimana Jalur mencegah double booking: row lock PostgreSQL, gate Redis NX, reaper hold, dan webhook pembayaran yang idempoten.",
};

const layers = [
  {
    label: "Layer 1",
    title: "Postgres row lock",
    subtitle: "source of truth",
    description:
      "Permintaan kursi membuka transaksi dan mengunci baris schedule_seats dengan SELECT … FOR UPDATE. Transaksi lain menunggu, lalu melihat status 'held' dan menerima 409.",
    code: `SELECT status, hold_expires_at
FROM schedule_seats
WHERE schedule_id = $1 AND seat_id = $2
FOR UPDATE;`,
  },
  {
    label: "Layer 2",
    title: "Redis NX + TTL",
    subtitle: "fast path",
    description:
      "Sebelum menyentuh DB, sebuah Lua script menulis kunci untuk semua kursi sekaligus — atomik, all-or-nothing. TTL 15 menit memastikan kunci tidak abadi bila proses mati.",
    code: `for i = 1, #KEYS do
  if redis.call('EXISTS', KEYS[i]) == 1 then
    return 0
  end
end
-- SET semua kunci dengan PX TTL`,
  },
  {
    label: "Layer 3",
    title: "Reaper tiap 30 detik",
    subtitle: "self-healing",
    description:
      "Worker mencari booking pending yang kedaluwarsa, mengunci barisnya, mengembalikan kursi ke available, lalu menghapus kunci Redis. Replica ganda pun aman karena update-nya bersyarat.",
    code: `UPDATE bookings SET status = 'expired'
WHERE id = $1 AND status = 'pending'
  AND expires_at <= now();`,
  },
];

const proof = `201 Created (winner) : 1
409 Conflict         : 99
other responses      : 0
error codes:
  SEAT_TAKEN          : 99

latency: p50=64ms p95=73ms max=73ms
RESULT: PASS — exactly 1 of 100 requests got the seat.`;

const decisions = [
  {
    title: "Postgres tetap sumber kebenaran",
    body: "Redis hanya gate cepat dan tidak pernah menentukan status akhir. Kalau Valkey mati, booking tetap konsisten lewat row lock — skenario ini punya test tersendiri.",
  },
  {
    title: "Hold = booking pending",
    body: "Tidak ada tabel hold terpisah. Booking pending adalah hold itu sendiri, jadi expiry, pembayaran, dan pembatalan memakai satu state machine yang sama.",
  },
  {
    title: "Webhook idempoten secara atomik",
    body: "Event callback dicatat di webhook_events dengan UNIQUE(provider, event_key) di transaksi yang sama dengan perubahan status. Callback dobel tidak pernah menerbitkan tiket kedua.",
  },
  {
    title: "Telat bayar = refund, bukan tiket",
    body: "Kalau pembayaran masuk setelah kursi dilepas, tiket tidak diterbitkan. Pembayaran dicatat lalu direfund — supaya tidak ada dua orang memegang kursi yang sama.",
  },
];

export default function EngineeringPage() {
  return (
    <>
      <section className="relative overflow-hidden border-b border-line bg-ink pb-16 pt-12 text-cream">
        <div className="pointer-events-none absolute inset-0 rail-grid opacity-[0.07]" />
        <div className="pointer-events-none absolute -right-24 -top-32 h-96 w-96 rounded-full bg-teal/25 blur-3xl" />
        <div className="pointer-events-none absolute -left-24 bottom-0 h-72 w-72 rounded-full bg-amber/10 blur-3xl" />

        <div className="container-page relative">
          <div className="flex items-center gap-3">
            <BrandMark className="h-9 w-9" />
            <span className="font-mono text-[10px] uppercase tracking-[0.24em] text-cream/40">
              engineering notes
            </span>
          </div>

          <div className="mt-10 grid gap-10 lg:grid-cols-[1.15fr_0.85fr] lg:items-end">
            <div>
              <span className="eyebrow-light">
                <SparkleIcon className="h-3.5 w-3.5" /> Di balik layar
              </span>
              <h1 className="mt-4 max-w-2xl font-display text-[clamp(2.6rem,5.5vw,4.6rem)] leading-[0.96]">
                Dua orang. Satu kursi. <span className="italic text-amber">Satu pemenang.</span>
              </h1>
              <p className="mt-6 max-w-xl text-sm leading-relaxed text-cream/60">
                Booking kereta terlihat sederhana sampai dua orang menekan kursi yang sama di
                milidetik yang sama. Halaman ini menjelaskan bagaimana Jalur menanganinya —
                bukan dengan asumsi, tapi dengan transaksi, kunci, dan test.
              </p>
            </div>

            <div className="rounded-3xl border border-cream/10 bg-cream/[0.04] p-5 font-mono text-[11px] leading-relaxed text-cream/70 backdrop-blur-sm">
              <div className="flex items-center gap-2 border-b border-cream/10 pb-3 text-[9px] uppercase tracking-[0.18em] text-cream/35">
                <span className="h-2 w-2 rounded-full bg-amber" /> concurrency proof
              </div>
              <pre className="mt-3 overflow-x-auto whitespace-pre-wrap text-[10px] leading-relaxed text-cream/60">
{`100 requests  →  seat 1B
1   booking created
99  rejected with 409
0   double bookings`}
              </pre>
              <div className="mt-3 flex items-center gap-2 border-t border-cream/10 pt-3 text-[9px] uppercase tracking-[0.16em] text-cream/35">
                <CheckCircleIcon className="h-3.5 w-3.5 text-teal-soft" /> integration test included
              </div>
            </div>
          </div>
        </div>
      </section>

      <section className="container-page pt-20">
        <span className="eyebrow">Arsitektur</span>
        <h2 className="mt-3 max-w-xl font-display text-[clamp(2rem,4vw,3rem)] leading-[1.02]">
          Satu sumber kebenaran, beberapa lapisan perlindungan
        </h2>

        <div className="mt-8 grid gap-4 lg:grid-cols-[1fr_auto_1fr_auto_1fr] lg:items-stretch">
          <div className="card flex flex-col justify-between p-5">
            <div>
              <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-cream text-teal">
                <TrainIcon className="h-5 w-5" />
              </span>
              <h3 className="mt-4 text-sm font-semibold">Next.js App Router</h3>
              <p className="mt-1 text-[11px] leading-relaxed text-muted">
                SSR halaman jadwal untuk SEO, seat map interaktif di client, countdown hold.
              </p>
            </div>
            <span className="mt-4 font-mono text-[9px] uppercase tracking-[0.16em] text-muted">
              Vercel · :3000
            </span>
          </div>

          <div className="hidden items-center justify-center text-muted lg:flex">
            <ArrowRightIcon className="h-5 w-5" />
          </div>

          <div className="card border-teal/25 bg-teal/[0.04] p-5">
            <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-teal text-cream">
              <LockIcon className="h-5 w-5" />
            </span>
            <h3 className="mt-4 text-sm font-semibold">Go + Gin API</h3>
            <p className="mt-1 text-[11px] leading-relaxed text-muted">
              Auth JWT, seat hold transaksional, endpoint pembayaran, webhook handler, worker
              reaper.
            </p>
            <span className="mt-4 inline-block font-mono text-[9px] uppercase tracking-[0.16em] text-teal">
              Railway · :8080
            </span>
          </div>

          <div className="hidden items-center justify-center text-muted lg:flex">
            <ArrowRightIcon className="h-5 w-5" />
          </div>

          <div className="card flex flex-col justify-between p-5">
            <div>
              <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-ink text-cream">
                <DatabaseIcon className="h-5 w-5" />
              </span>
              <h3 className="mt-4 text-sm font-semibold">PostgreSQL 17</h3>
              <p className="mt-1 text-[11px] leading-relaxed text-muted">
                Satu baris inventaris per kursi per jadwal. Transaksi, row lock, dan constraint
                unik menjaga integritas.
              </p>
            </div>
            <span className="mt-4 font-mono text-[9px] uppercase tracking-[0.16em] text-muted">
              Neon · source of truth
            </span>
          </div>
        </div>

        <div className="mt-4 grid gap-4 sm:grid-cols-3">
          <div className="rounded-2xl border border-line bg-paper p-4">
            <p className="flex items-center gap-2 text-xs font-semibold">
              <LockIcon className="h-4 w-4 text-teal" /> Redis 7 / Valkey
            </p>
            <p className="mt-1.5 text-[11px] leading-relaxed text-muted">
              Seat gate NX + TTL, lock reaper, dan sinyal cepat — bukan sumber kebenaran.
            </p>
          </div>
          <div className="rounded-2xl border border-line bg-paper p-4">
            <p className="flex items-center gap-2 text-xs font-semibold">
              <TicketIcon className="h-4 w-4 text-teal" /> Xendit
            </p>
            <p className="mt-1.5 text-[11px] leading-relaxed text-muted">
              Invoice sandbox + callback bertanda tangan. Mode mock membuat demo tetap jalan
              offline.
            </p>
          </div>
          <div className="rounded-2xl border border-line bg-paper p-4">
            <p className="flex items-center gap-2 text-xs font-semibold">
              <QrIcon className="h-4 w-4 text-teal" /> QR e-ticket
            </p>
            <p className="mt-1.5 text-[11px] leading-relaxed text-muted">
              Kode acak tak tertebak, QR dirender server, tiket bisa dicetak atau disimpan PDF.
            </p>
          </div>
        </div>
      </section>

      <section className="container-page pt-20">
        <span className="eyebrow">Seat hold</span>
        <h2 className="mt-3 max-w-2xl font-display text-[clamp(2rem,4vw,3rem)] leading-[1.02]">
          Tiga lapisan, satu aturan: tidak ada kursi terjual dua kali
        </h2>

        <div className="mt-8 space-y-4">
          {layers.map((layer) => (
            <div key={layer.label} className="card grid gap-6 p-6 md:grid-cols-[0.9fr_1.1fr]">
              <div>
                <div className="flex items-center gap-2">
                  <span className="rounded-full bg-ink px-2.5 py-1 font-mono text-[9px] uppercase tracking-[0.12em] text-cream">
                    {layer.label}
                  </span>
                  <span className="font-mono text-[9px] uppercase tracking-[0.14em] text-muted">
                    {layer.subtitle}
                  </span>
                </div>
                <h3 className="mt-3 font-display text-2xl">{layer.title}</h3>
                <p className="mt-2 text-xs leading-relaxed text-muted">{layer.description}</p>
              </div>
              <pre className="overflow-x-auto rounded-2xl bg-ink p-4 font-mono text-[10px] leading-relaxed text-cream/70">
                {layer.code}
              </pre>
            </div>
          ))}
        </div>
      </section>

      <section className="container-page pt-20">
        <div className="grid gap-6 lg:grid-cols-[1fr_0.8fr]">
          <div className="rounded-[2rem] bg-ink p-7 text-cream sm:p-9">
            <span className="eyebrow-light">Bukti, bukan klaim</span>
            <h2 className="mt-3 font-display text-[clamp(1.8rem,3.4vw,2.6rem)] leading-[1.04]">
              Hasil load test sungguhan
            </h2>
            <p className="mt-3 max-w-md text-xs leading-relaxed text-cream/55">
              Dijalankan lewat HTTP ke API lokal, 100 goroutine menyerbu satu kursi pada saat
              yang sama. Skripnya ada di <code className="font-mono text-[11px] text-amber">backend/cmd/loadtest</code>.
            </p>
            <pre className="mt-5 overflow-x-auto rounded-2xl border border-cream/10 bg-black/20 p-4 font-mono text-[10px] leading-relaxed text-cream/65">
              {proof}
            </pre>
          </div>

          <div className="space-y-3">
            {[
              {
                icon: ClockIcon,
                title: "Hold expiry",
                body: "Test memakai TTL 400ms: booking expired, kursi kembali available, lalu bisa dipesan user lain.",
              },
              {
                icon: ShieldIcon,
                title: "Redis down",
                body: "Dengan cache dimatikan total, 50 racer tetap menghasilkan tepat satu booking.",
              },
              {
                icon: TicketIcon,
                title: "Webhook dobel",
                body: "25 callback identik paralel: satu diproses, 24 duplicate, satu tiket, satu event.",
              },
            ].map((item) => (
              <div key={item.title} className="rounded-2xl border border-line bg-paper p-5">
                <p className="flex items-center gap-2 text-sm font-semibold">
                  <item.icon className="h-4 w-4 text-teal" /> {item.title}
                </p>
                <p className="mt-1.5 text-[11px] leading-relaxed text-muted">{item.body}</p>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section className="container-page pt-20">
        <span className="eyebrow">Keputusan desain</span>
        <h2 className="mt-3 max-w-xl font-display text-[clamp(2rem,4vw,3rem)] leading-[1.02]">
          Trade-off yang diambil sadar
        </h2>

        <div className="mt-8 grid gap-4 sm:grid-cols-2">
          {decisions.map((decision) => (
            <div key={decision.title} className="rounded-2xl border border-line bg-paper p-5">
              <p className="flex items-start gap-2 text-sm font-semibold">
                <CheckCircleIcon className="mt-0.5 h-4 w-4 flex-none text-teal" />
                {decision.title}
              </p>
              <p className="mt-2 pl-6 text-[11px] leading-relaxed text-muted">{decision.body}</p>
            </div>
          ))}
        </div>
      </section>

      <section className="container-page pt-20">
        <div className="flex flex-col items-start justify-between gap-6 rounded-[2.5rem] border border-line bg-[linear-gradient(110deg,var(--color-sand)_0%,var(--color-paper)_60%)] px-8 py-10 sm:flex-row sm:items-center">
          <div>
            <p className="eyebrow">Coba sendiri</p>
            <h2 className="mt-2 max-w-lg font-display text-[clamp(1.8rem,3.4vw,2.6rem)] leading-[1.04]">
              Lihat alurnya dari sisi penumpang.
            </h2>
            <p className="mt-2 text-xs text-muted">
              Pakai akun demo <span className="font-mono">demo@jalur.id / demo1234</span>.
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <Link href="/search" className="btn-primary gap-2">
              Cari tiket <ArrowRightIcon className="h-4 w-4" />
            </Link>
            <Link href="/login" className="btn-outline">
              Masuk demo
            </Link>
          </div>
        </div>
      </section>
    </>
  );
}
