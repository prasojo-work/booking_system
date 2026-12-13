import Link from "next/link";

import { SearchForm } from "@/components/search-form";
import {
  ArrowRightIcon,
  CheckCircleIcon,
  ClockIcon,
  LockIcon,
  QrIcon,
  RouteIcon,
  ShieldIcon,
  SparkleIcon,
  TicketIcon,
  TrainIcon,
} from "@/components/icons";
import { BrandMark } from "@/components/logo";
import { serverApiUrl } from "@/lib/api";
import { formatDateShort, formatDurationShort, formatRupiah, tomorrowJakarta } from "@/lib/format";
import type { Station } from "@/lib/types";

export const revalidate = 1800;

const fallbackStations: Station[] = [
  { id: "gmr", code: "GMR", name: "Gambir", city: "Jakarta" },
  { id: "mri", code: "MRI", name: "Manggarai", city: "Jakarta" },
  { id: "bdg", code: "BDG", name: "Bandung", city: "Bandung" },
  { id: "kac", code: "KAC", name: "Kiaracondong", city: "Bandung" },
  { id: "yk", code: "YK", name: "Yogyakarta Tugu", city: "Yogyakarta" },
  { id: "slo", code: "SLO", name: "Solo Balapan", city: "Surakarta" },
  { id: "smt", code: "SMT", name: "Semarang Tawang", city: "Semarang" },
  { id: "pwt", code: "PWT", name: "Purwokerto", city: "Purwokerto" },
  { id: "sgu", code: "SGU", name: "Surabaya Gubeng", city: "Surabaya" },
  { id: "ml", code: "ML", name: "Malang", city: "Malang" },
];

async function getStations(): Promise<Station[]> {
  try {
    const res = await fetch(`${serverApiUrl()}/stations`, { next: { revalidate: 1800 } });
    if (!res.ok) return fallbackStations;
    const payload = (await res.json()) as { data?: Station[] };
    return payload.data && payload.data.length > 0 ? payload.data : fallbackStations;
  } catch {
    return fallbackStations;
  }
}

const popularRoutes = [
  {
    origin: "GMR",
    destination: "BDG",
    from: "Jakarta",
    to: "Bandung",
    train: "Argo Parahyangan",
    price: 250_000,
    duration: 180,
    featured: true,
    note: "Favorit akhir pekan",
  },
  {
    origin: "GMR",
    destination: "YK",
    from: "Jakarta",
    to: "Yogyakarta",
    train: "Taksaka",
    price: 480_000,
    duration: 420,
    note: "Kelas eksekutif",
  },
  {
    origin: "BDG",
    destination: "SGU",
    from: "Bandung",
    to: "Surabaya",
    train: "Turangga",
    price: 600_000,
    duration: 660,
    note: "Perjalanan malam",
  },
  {
    origin: "GMR",
    destination: "SGU",
    from: "Jakarta",
    to: "Surabaya",
    train: "Argo Bromo Anggrek",
    price: 650_000,
    duration: 720,
    note: "Rute terpanjang",
  },
];

const steps = [
  {
    number: "01",
    title: "Cari & pilih jadwal",
    description:
      "Masukkan asal, tujuan, dan tanggal. Jalur menampilkan sisa kursi per jadwal secara real-time.",
    icon: RouteIcon,
  },
  {
    number: "02",
    title: "Kunci kursimu",
    description:
      "Pilih nomor kursi dari peta gerbong. Kursi langsung ditahan 15 menit — hanya untukmu.",
    icon: LockIcon,
  },
  {
    number: "03",
    title: "Bayar, tiket terbit",
    description:
      "Selesaikan pembayaran dan e-tiket ber-QR langsung terbit. Tunjukkan QR-nya saat boarding.",
    icon: QrIcon,
  },
];

const faqs = [
  {
    question: "Bagaimana Jalur mencegah dua orang memesan kursi yang sama?",
    answer:
      "Setiap kursi per jadwal punya satu baris inventaris di PostgreSQL. Saat kamu menekan pesan, server mengunci baris itu (SELECT … FOR UPDATE) dan hanya satu transaksi yang bisa mengubahnya. Lapisan Redis menambahkan penguncian cepat dengan TTL, dan reaper otomatis mengembalikan kursi yang hold-nya habis.",
  },
  {
    question: "Berapa lama kursi ditahan setelah saya pilih?",
    answer:
      "15 menit. Hitungan mundur muncul di halaman pembayaran. Kalau waktu habis, kursi otomatis dilepas dan bisa dipesan orang lain — tanpa perlu menunggu admin.",
  },
  {
    question: "Apa yang terjadi jika saya membayar setelah hold kedaluwarsa?",
    answer:
      "Sistem menolak menerbitkan tiket karena kursi sudah dilepas. Pembayaran yang telanjur masuk dicatat dan dikembalikan melalui proses refund — skenario ini diuji otomatis di test suite (late payment refund).",
  },
  {
    question: "Bisakah saya membatalkan tiket dan minta refund?",
    answer:
      "Bisa, selama jadwal belum berangkat. Pesanan yang belum dibayar langsung membebaskan kursi; pesanan yang sudah dibayar diproses refund-nya dan e-tiket otomatis dinonaktifkan.",
  },
];

const qrPattern = [
  1, 1, 1, 0, 1, 1, 1, 0, 0, 1, 1, 0, 1, 1, 1, 0, 1, 1, 0, 0, 1, 0, 1, 1, 1,
];

function BoardingPassVisual() {
  const travelDate = formatDateShort(`${tomorrowJakarta()}T09:00:00+07:00`);

  return (
    <div className="relative mx-auto w-full max-w-[430px] animate-rise delay-2">
      <div className="absolute -inset-8 rounded-[3rem] bg-teal/[0.07] blur-2xl" />
      <div className="relative -rotate-[2.5deg] overflow-hidden rounded-[28px] border border-line bg-paper shadow-[0_50px_90px_-50px_rgba(17,28,23,0.65)] transition-transform duration-500 hover:-rotate-1">
        <div className="flex items-center justify-between border-b border-dashed border-line px-6 py-4">
          <div className="flex items-center gap-2">
            <BrandMark className="h-7 w-7" />
            <span className="font-display text-xl">jalur</span>
          </div>
          <div className="text-right">
            <p className="font-mono text-[9px] uppercase tracking-[0.24em] text-muted">
              boarding pass
            </p>
            <span className="mt-2 inline-flex items-center gap-1.5 rounded-full bg-amber px-2.5 py-1 font-mono text-[10px] font-semibold text-ink">
              <ClockIcon className="h-3 w-3" /> HOLD 14:59
            </span>
          </div>
        </div>

        <div className="px-6 pt-6">
          <div className="flex justify-between font-mono text-[10px] uppercase tracking-[0.16em] text-muted">
            <span>Dari</span>
            <span>Ke</span>
          </div>
          <div className="mt-2 flex items-end justify-between gap-3">
            <div>
              <p className="font-display text-[52px] leading-[0.9]">GMR</p>
              <p className="mt-2 text-[11px] text-muted">Gambir · Jakarta</p>
            </div>
            <div className="flex flex-1 flex-col items-center pb-3">
              <div className="flex w-full items-center gap-2 text-ink/40">
                <span className="h-1.5 w-1.5 rounded-full bg-ink/30" />
                <span className="h-px flex-1 border-t border-dashed border-ink/25" />
                <TrainIcon className="h-4 w-4 text-teal" />
                <span className="h-px flex-1 border-t border-dashed border-ink/25" />
                <span className="h-1.5 w-1.5 rounded-full bg-amber" />
              </div>
              <span className="mt-1.5 font-mono text-[9px] uppercase tracking-[0.14em] text-muted">
                3 jam
              </span>
            </div>
            <div className="text-right">
              <p className="font-display text-[52px] leading-[0.9]">BDG</p>
              <p className="mt-2 text-[11px] text-muted">Bandung · Jawa Barat</p>
            </div>
          </div>

          <div className="mt-6 grid grid-cols-3 gap-2 rounded-2xl bg-cream/80 p-3.5">
            <div>
              <p className="text-[9px] uppercase tracking-[0.14em] text-muted">Kereta</p>
              <p className="mt-1 text-[11px] font-semibold leading-tight">Argo Parahyangan</p>
            </div>
            <div>
              <p className="text-[9px] uppercase tracking-[0.14em] text-muted">Tanggal</p>
              <p className="mt-1 text-[11px] font-semibold leading-tight">{travelDate}</p>
            </div>
            <div>
              <p className="text-[9px] uppercase tracking-[0.14em] text-muted">Kursi</p>
              <p className="mt-1 text-[11px] font-semibold leading-tight">1A · EKS-1</p>
            </div>
          </div>
        </div>

        <div className="perforation my-5 border-t border-dashed border-line" />

        <div className="flex items-end justify-between px-6 pb-6">
          <div className="font-mono">
            <p className="text-[9px] uppercase tracking-[0.16em] text-muted">Boarding</p>
            <p className="mt-1 text-xl font-medium">06:30</p>
          </div>

          <div className="grid grid-cols-5 gap-[3px] rounded-lg bg-ink p-2.5" aria-hidden="true">
            {qrPattern.map((cell, index) => (
              <span
                key={index}
                className={`h-[9px] w-[9px] rounded-[1.5px] ${cell ? "bg-cream" : "bg-ink"}`}
              />
            ))}
          </div>

          <div className="text-right font-mono">
            <p className="text-[9px] uppercase tracking-[0.16em] text-muted">Gerbong</p>
            <p className="mt-1 text-xl font-medium">03</p>
          </div>
        </div>
      </div>

      <div className="mt-5 flex flex-wrap items-center justify-center gap-x-4 gap-y-2 text-[10px] text-ink/55">
        <span className="inline-flex items-center gap-1.5">
          <ShieldIcon className="h-3.5 w-3.5 text-teal" /> Aman dari double booking
        </span>
        <span className="h-3 w-px bg-line" />
        <span className="inline-flex items-center gap-1.5">
          <LockIcon className="h-3.5 w-3.5 text-teal" /> Hold 15 menit
        </span>
      </div>
    </div>
  );
}

export default async function HomePage() {
  const stations = await getStations();

  return (
    <>
      <section className="relative overflow-hidden border-b border-ink/[0.06]">
        <div className="pointer-events-none absolute inset-0 rail-grid opacity-60" />
        <div className="pointer-events-none absolute -right-40 -top-48 h-[520px] w-[520px] rounded-full bg-amber/[0.12] blur-3xl" />
        <div className="pointer-events-none absolute -left-40 top-40 h-[420px] w-[420px] rounded-full bg-teal/[0.08] blur-3xl" />

        <div className="container-page relative pb-16 pt-12 lg:pt-20">
          <div className="grid items-center gap-14 lg:grid-cols-[1.06fr_0.94fr]">
            <div className="animate-rise">
              <span className="eyebrow">
                <span className="pulse-dot h-1.5 w-1.5 rounded-full bg-amber" />
                Kereta antarkota · tanpa drama
              </span>

              <h1 className="mt-5 max-w-[15ch] font-display text-[clamp(2.7rem,7vw,5.4rem)] leading-[1.04] tracking-[-0.02em] sm:leading-[0.95]">
                Kemana kereta{" "}
                <span className="relative inline-block italic text-teal">
                  membawamu
                  <svg
                    className="absolute -bottom-2 left-0 w-full text-amber"
                    viewBox="0 0 300 12"
                    fill="none"
                    aria-hidden="true"
                  >
                    <path
                      d="M2 9c60-6 130-7 296-3"
                      stroke="currentColor"
                      strokeWidth="3"
                      strokeLinecap="round"
                    />
                  </svg>
                </span>{" "}
                <br className="sm:hidden" />
                pekan ini?
              </h1>

              <p className="mt-6 max-w-lg text-pretty text-[15px] leading-relaxed text-muted sm:text-base">
                Pilih jadwal, tentukan kursi persisnya, lalu tahan 15 menit sambil kamu
                menyelesaikan pembayaran. Satu kursi tidak akan pernah terjual dua kali.
              </p>

              <div className="mt-8 flex flex-wrap items-center gap-x-7 gap-y-3 text-xs text-ink-soft">
                <span className="inline-flex items-center gap-2">
                  <CheckCircleIcon className="h-4 w-4 text-teal" />
                  Tanpa biaya tersembunyi
                </span>
                <span className="inline-flex items-center gap-2">
                  <CheckCircleIcon className="h-4 w-4 text-teal" />
                  E-tiket QR instan
                </span>
                <span className="inline-flex items-center gap-2">
                  <CheckCircleIcon className="h-4 w-4 text-teal" />
                  Refund sebelum berangkat
                </span>
              </div>

              <div className="mt-9 flex items-center gap-4 border-t border-line pt-6 sm:gap-6">
                <div>
                  <p className="font-display text-3xl">10</p>
                  <p className="text-[10px] uppercase tracking-[0.1em] text-muted sm:text-[11px]">Stasiun</p>
                </div>
                <div className="h-8 w-px bg-line" />
                <div>
                  <p className="font-display text-3xl">24</p>
                  <p className="text-[10px] uppercase tracking-[0.1em] text-muted sm:text-[11px]">Rute harian</p>
                </div>
                <div className="h-8 w-px bg-line" />
                <div>
                  <p className="font-display text-3xl">15m</p>
                  <p className="text-[10px] uppercase tracking-[0.1em] text-muted sm:text-[11px]">Hold kursi</p>
                </div>
              </div>
            </div>

            <BoardingPassVisual />
          </div>

          <div className="relative z-20 mt-14">
            <SearchForm stations={stations} />
          </div>
        </div>
      </section>

      <section id="rute" className="container-page scroll-mt-24 pt-20">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <span className="eyebrow">Rute populer</span>
            <h2 className="mt-3 max-w-xl font-display text-[clamp(2.2rem,4vw,3.2rem)] leading-[1.02]">
              Tujuan favorit minggu ini
            </h2>
          </div>
          <Link href="/search" className="link-underline text-sm">
            Lihat semua jadwal <ArrowRightIcon className="h-4 w-4" />
          </Link>
        </div>

        <div className="mt-8 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {popularRoutes.map((route) => (
            <Link
              key={`${route.origin}-${route.destination}`}
              href={`/search?origin=${route.origin}&destination=${route.destination}`}
              className={`group relative flex flex-col justify-between overflow-hidden rounded-3xl border p-6 transition-all duration-300 hover:-translate-y-1 ${
                route.featured
                  ? "border-transparent bg-pine text-cream hover:shadow-[0_30px_50px_-30px_rgba(18,59,48,0.8)]"
                  : "border-line bg-paper hover:border-teal/30 hover:shadow-[0_25px_45px_-35px_rgba(17,28,23,0.5)]"
              }`}
            >
              {route.featured ? (
                <div className="pointer-events-none absolute -right-16 -top-16 h-52 w-52 rounded-full border border-cream/10" />
              ) : null}

              <div className="relative">
                <div className="flex items-center justify-between gap-2">
                  <span
                    className={`font-mono text-[9px] uppercase tracking-[0.16em] ${
                      route.featured ? "text-cream/50" : "text-muted"
                    }`}
                  >
                    {route.note}
                  </span>
                  <span
                    className={`flex h-8 w-8 flex-none items-center justify-center rounded-full border transition-transform duration-300 group-hover:rotate-45 ${
                      route.featured
                        ? "border-cream/20 text-cream/80"
                        : "border-line text-ink-soft"
                    }`}
                  >
                    <ArrowRightIcon className="h-3.5 w-3.5" />
                  </span>
                </div>

                <div className="mt-7">
                  <p className="font-display text-[40px] leading-none">{route.from}</p>
                  <p
                    className={`mt-2 text-[10px] uppercase tracking-[0.14em] ${
                      route.featured ? "text-cream/45" : "text-muted"
                    }`}
                  >
                    {route.origin}
                  </p>
                </div>

                <div className="my-3 flex items-center gap-2">
                  <span
                    className={`h-px flex-1 border-t border-dashed ${
                      route.featured ? "border-cream/25" : "border-ink/20"
                    }`}
                  />
                  <TrainIcon
                    className={`h-3.5 w-3.5 ${route.featured ? "text-amber" : "text-teal"}`}
                  />
                  <span
                    className={`h-px flex-1 border-t border-dashed ${
                      route.featured ? "border-cream/25" : "border-ink/20"
                    }`}
                  />
                </div>

                <p className="font-display text-[40px] leading-none">{route.to}</p>
                <p
                  className={`mt-2 text-[10px] uppercase tracking-[0.14em] ${
                    route.featured ? "text-cream/45" : "text-muted"
                  }`}
                >
                  {route.destination}
                </p>
              </div>

              <div
                className={`relative mt-6 border-t pt-4 ${
                  route.featured ? "border-cream/15" : "border-line"
                }`}
              >
                <p
                  className={`truncate text-[11px] ${
                    route.featured ? "text-cream/55" : "text-muted"
                  }`}
                >
                  {route.train} · Eksekutif
                </p>
                <div className="mt-2 flex items-end justify-between gap-2">
                  <p
                    className={`font-mono text-[11px] ${
                      route.featured ? "text-cream/45" : "text-muted"
                    }`}
                  >
                    {formatDurationShort(route.duration)}
                  </p>
                  <div className="text-right">
                    <p
                      className={`text-[9px] uppercase tracking-[0.12em] ${
                        route.featured ? "text-cream/40" : "text-muted"
                      }`}
                    >
                      Mulai
                    </p>
                    <p
                      className={`whitespace-nowrap text-lg font-semibold leading-tight ${
                        route.featured ? "text-amber" : "text-ink"
                      }`}
                    >
                      {formatRupiah(route.price)}
                    </p>
                  </div>
                </div>
              </div>
            </Link>
          ))}
        </div>
      </section>

      <section id="cara-kerja" className="container-page scroll-mt-24 pt-24">
        <div className="grid gap-12 lg:grid-cols-[0.85fr_1.15fr]">
          <div>
            <span className="eyebrow">Cara kerja</span>
            <h2 className="mt-3 max-w-md font-display text-[clamp(2.2rem,4vw,3.2rem)] leading-[1.02]">
              Tiga langkah, satu kursi yang pasti milikmu
            </h2>
            <p className="mt-5 max-w-sm text-sm leading-relaxed text-muted">
              Alur yang sengaja dibuat pendek. Tidak ada langkah tambahan, tidak ada kursi
              yang bisa direbut di detik terakhir.
            </p>

            <div className="mt-8 rounded-3xl border border-line bg-paper/60 p-5">
              <div className="flex items-center gap-3">
                <span className="flex h-10 w-10 items-center justify-center rounded-full bg-ink text-cream">
                  <ClockIcon className="h-5 w-5" />
                </span>
                <div>
                  <p className="text-sm font-semibold">Hold 15 menit, otomatis lepas</p>
                  <p className="text-xs text-muted">
                    Reaper berjalan tiap 30 detik — tidak perlu klik apa pun.
                  </p>
                </div>
              </div>
            </div>
          </div>

          <div className="space-y-3">
            {steps.map((step) => (
              <div
                key={step.number}
                className="group flex gap-5 rounded-3xl border border-line bg-paper p-6 transition-colors hover:border-teal/30"
              >
                <div className="flex flex-col items-center">
                  <span className="font-mono text-[11px] text-muted">{step.number}</span>
                  <span className="mt-2 flex h-11 w-11 items-center justify-center rounded-2xl bg-cream text-teal transition-colors group-hover:bg-teal group-hover:text-cream">
                    <step.icon className="h-5 w-5" />
                  </span>
                </div>
                <div className="pt-0.5">
                  <h3 className="text-lg font-semibold">{step.title}</h3>
                  <p className="mt-1.5 text-sm leading-relaxed text-muted">
                    {step.description}
                  </p>
                </div>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section className="container-page pt-24">
        <div className="grain relative overflow-hidden rounded-[2.5rem] bg-ink px-7 py-12 text-cream sm:px-12 sm:py-16">
          <div className="pointer-events-none absolute -right-24 -top-24 h-80 w-80 rounded-full bg-teal/25 blur-3xl" />
          <div className="pointer-events-none absolute bottom-0 left-0 right-0 h-40 opacity-[0.07]">
            <div className="flex h-full items-end gap-6 px-8">
              {Array.from({ length: 14 }).map((_, index) => (
                <div key={index} className="h-full w-px bg-cream" />
              ))}
            </div>
          </div>

          <div className="relative grid gap-12 lg:grid-cols-[1.05fr_0.95fr] lg:items-center">
            <div>
              <span className="eyebrow-light">
                <SparkleIcon className="h-3.5 w-3.5" /> Di balik layar
              </span>
              <h2 className="mt-4 max-w-xl font-display text-[clamp(2.2rem,4vw,3.4rem)] leading-[1.02]">
                Dua orang, satu kursi. Tidak ada yang dobel.
              </h2>
              <p className="mt-5 max-w-lg text-sm leading-relaxed text-cream/60">
                Setiap permintaan kursi melewati row lock PostgreSQL, gate Redis NX dengan
                TTL, dan reaper yang mengembalikan hold kedaluwarsa. Buktinya bukan klaim —
                ada test 100 request paralel yang harus menghasilkan tepat satu pemenang.
              </p>

              <div className="mt-7 flex flex-wrap gap-2">
                {["Postgres row lock", "Redis NX + TTL", "Idempotent webhook", "Refund aman"].map(
                  (item) => (
                    <span
                      key={item}
                      className="inline-flex items-center gap-1.5 rounded-full border border-cream/15 bg-cream/[0.04] px-3 py-1.5 text-[11px] text-cream/70"
                    >
                      <CheckCircleIcon className="h-3.5 w-3.5 text-amber" />
                      {item}
                    </span>
                  ),
                )}
              </div>

              <div className="mt-8 flex flex-wrap gap-3">
                <Link href="/engineering" className="btn-amber">
                  Baca cara kerjanya <ArrowRightIcon className="h-4 w-4" />
                </Link>
                <Link
                  href="/search"
                  className="btn border border-cream/20 px-5 py-3 text-cream hover:bg-cream/10"
                >
                  Coba cari tiket
                </Link>
              </div>
            </div>

            <div className="relative rounded-3xl border border-cream/10 bg-cream/[0.04] p-6 backdrop-blur-sm">
              <div className="flex items-center justify-between text-[10px] uppercase tracking-[0.18em] text-cream/40">
                <span>100 request paralel</span>
                <span className="font-mono text-amber">1 pemenang</span>
              </div>

              <div className="mt-5 flex h-24 items-end gap-[5px]" aria-hidden="true">
                {Array.from({ length: 40 }).map((_, index) => (
                  <div
                    key={index}
                    className={`flex-1 rounded-t-sm transition-all ${
                      index === 17 ? "bg-amber" : "bg-cream/15"
                    }`}
                    style={{ height: `${index === 17 ? 100 : 32 + ((index * 37) % 34)}%` }}
                  />
                ))}
              </div>

              <div className="mt-5 grid grid-cols-3 gap-3 border-t border-cream/10 pt-5">
                <div>
                  <p className="font-mono text-2xl text-cream">1</p>
                  <p className="text-[10px] uppercase tracking-[0.12em] text-cream/40">
                    Booking jadi
                  </p>
                </div>
                <div>
                  <p className="font-mono text-2xl text-cream">99</p>
                  <p className="text-[10px] uppercase tracking-[0.12em] text-cream/40">
                    Ditolak 409
                  </p>
                </div>
                <div>
                  <p className="font-mono text-2xl text-cream">0</p>
                  <p className="text-[10px] uppercase tracking-[0.12em] text-cream/40">
                    Double book
                  </p>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      <section id="faq" className="container-page scroll-mt-24 pt-24">
        <div className="grid gap-12 lg:grid-cols-[0.8fr_1.2fr]">
          <div>
            <span className="eyebrow">FAQ</span>
            <h2 className="mt-3 max-w-sm font-display text-[clamp(2.2rem,4vw,3.2rem)] leading-[1.02]">
              Hal yang biasanya ditanyakan
            </h2>
            <p className="mt-5 max-w-xs text-sm leading-relaxed text-muted">
              Jawaban singkat untuk pertanyaan yang paling sering muncul — teknis maupun
              praktis.
            </p>
            <div className="mt-8 flex items-center gap-3 rounded-2xl border border-line bg-paper p-4">
              <span className="flex h-10 w-10 items-center justify-center rounded-full bg-teal/10 text-teal">
                <TicketIcon className="h-5 w-5" />
              </span>
              <div>
                <p className="text-sm font-semibold">Coba akun demo</p>
                <p className="font-mono text-[11px] text-muted">demo@jalur.id · demo1234</p>
              </div>
            </div>
          </div>

          <div className="divide-y divide-line rounded-3xl border border-line bg-paper">
            {faqs.map((faq) => (
              <details key={faq.question} className="group px-6 py-5">
                <summary className="flex cursor-pointer list-none items-center justify-between gap-4 text-left">
                  <span className="text-[15px] font-semibold">{faq.question}</span>
                  <span className="flex h-7 w-7 flex-none items-center justify-center rounded-full border border-line text-ink-soft transition group-open:rotate-45 group-open:border-teal group-open:text-teal">
                    <svg viewBox="0 0 24 24" className="h-3.5 w-3.5" fill="none" stroke="currentColor" strokeWidth="2">
                      <path d="M12 5v14M5 12h14" strokeLinecap="round" />
                    </svg>
                  </span>
                </summary>
                <p className="mt-3 pr-8 text-sm leading-relaxed text-muted">{faq.answer}</p>
              </details>
            ))}
          </div>
        </div>
      </section>

      <section className="container-page pt-24">
        <div className="flex flex-col items-start justify-between gap-8 rounded-[2.5rem] border border-line bg-[linear-gradient(110deg,var(--color-sand)_0%,var(--color-paper)_55%)] px-8 py-12 sm:flex-row sm:items-center sm:px-12">
          <div>
            <span className="eyebrow">Siap berangkat?</span>
            <h2 className="mt-3 max-w-lg font-display text-[clamp(2rem,3.6vw,3rem)] leading-[1.02]">
              Kursi terbaikmu tinggal satu klik.
            </h2>
          </div>
          <Link href="/search" className="btn-primary gap-2 px-6 py-3.5">
            Cari tiket sekarang <ArrowRightIcon className="h-4 w-4" />
          </Link>
        </div>
      </section>
    </>
  );
}
