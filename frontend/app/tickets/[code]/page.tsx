import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import {
  AlertIcon,
  ArrowLeftIcon,
  CheckCircleIcon,
  QrIcon,
  SeatIcon,
  ShieldIcon,
  TicketIcon,
  TrainIcon,
} from "@/components/icons";
import { BrandMark } from "@/components/logo";
import { PrintTicketButton } from "@/components/print-button";
import { ClassBadge, ErrorState } from "@/components/ui";
import { api, ApiError } from "@/lib/api";
import {
  classLabel,
  formatDateLong,
  formatRupiah,
  formatTime,
  maskId,
} from "@/lib/format";
import type { Ticket } from "@/lib/types";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "E-tiket",
  robots: { index: false, follow: false },
};

export default async function TicketPage({ params }: { params: Promise<{ code: string }> }) {
  const { code } = await params;

  let ticket: Ticket | null = null;
  let errorMessage: string | null = null;

  try {
    ticket = await api.ticket(code);
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      notFound();
    }
    errorMessage =
      error instanceof ApiError ? error.message : "Tidak bisa memuat tiket. Coba lagi.";
  }

  if (errorMessage) {
    return (
      <div className="container-page py-16">
        <ErrorState
          title="Tiket tidak tersedia"
          message={errorMessage}
          actionHref="/orders"
          actionLabel="Kembali ke pesanan"
        />
      </div>
    );
  }

  if (!ticket) {
    notFound();
  }

  const departure = new Date(ticket.departure_at);
  const durationMinutes = Math.round(
    (new Date(ticket.arrival_at).getTime() - departure.getTime()) / 60000,
  );
  const cancelled = ticket.booking_status === "cancelled" || ticket.booking_status === "expired";

  return (
    <div className="relative overflow-hidden py-8 sm:py-12">
      <div className="pointer-events-none absolute inset-0 rail-grid opacity-40" />
      <div className="pointer-events-none absolute -left-24 top-24 h-72 w-72 rounded-full bg-teal/[0.09] blur-3xl" />
      <div className="pointer-events-none absolute -right-24 top-10 h-80 w-80 rounded-full bg-amber/[0.12] blur-3xl" />

      <div className="container-page relative">
        <div className="no-print flex flex-wrap items-center justify-between gap-3">
          <Link
            href="/orders"
            className="inline-flex items-center gap-2 text-xs font-semibold text-muted transition hover:text-ink"
          >
            <ArrowLeftIcon className="h-3.5 w-3.5" /> Pesanan saya
          </Link>
          <PrintTicketButton />
        </div>

        <div className="mx-auto mt-6 max-w-3xl">
          {!ticket.valid ? (
            <div className="no-print mb-4 flex items-start gap-3 rounded-2xl border border-clay/25 bg-clay/[0.06] px-4 py-3">
              <AlertIcon className="mt-0.5 h-4 w-4 flex-none text-clay" />
              <p className="text-xs leading-relaxed text-clay">
                {cancelled
                  ? "Tiket ini sudah tidak berlaku karena pesanannya dibatalkan atau kedaluwarsa."
                  : "Tiket ini tidak dapat digunakan. Hubungi layanan pelanggan bila kamu merasa ini keliru."}
              </p>
            </div>
          ) : null}

          <article className="print-ticket relative overflow-hidden rounded-[2rem] border border-line bg-paper shadow-[0_40px_80px_-50px_rgba(17,28,23,0.6)]">
            <div className="grain absolute inset-x-0 top-0 h-40 bg-[radial-gradient(120%_140%_at_10%_0%,rgba(30,107,87,0.14),transparent_60%)]" />

            <header className="relative flex flex-wrap items-start justify-between gap-4 px-6 pb-6 pt-6 sm:px-9">
              <div className="flex items-center gap-3">
                <BrandMark className="h-11 w-11" />
                <div>
                  <p className="font-display text-2xl leading-none">jalur</p>
                  <p className="mt-1 font-mono text-[9px] uppercase tracking-[0.22em] text-muted">
                    e-ticket · boarding pass
                  </p>
                </div>
              </div>

              <div className="text-right">
                <div
                  className={`inline-flex rotate-[-4deg] items-center gap-1.5 rounded-lg border-2 px-3 py-1.5 font-mono text-[10px] font-bold uppercase tracking-[0.14em] ${
                    ticket.valid
                      ? "border-teal/50 text-teal"
                      : "border-clay/50 text-clay"
                  }`}
                >
                  {ticket.valid ? (
                    <>
                      <CheckCircleIcon className="h-3.5 w-3.5" /> Sah
                    </>
                  ) : (
                    <>
                      <AlertIcon className="h-3.5 w-3.5" /> Tidak berlaku
                    </>
                  )}
                </div>
                <p className="mt-2 font-mono text-[11px] text-muted">{ticket.code}</p>
              </div>
            </header>

            <div className="relative px-6 pb-2 sm:px-9">
              <div className="flex flex-wrap items-center gap-2">
                <span className="inline-flex items-center gap-1.5 rounded-full bg-teal/10 px-3 py-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-teal">
                  <TrainIcon className="h-3.5 w-3.5" /> {ticket.train.name}
                </span>
                <ClassBadge value={ticket.train.class} />
                <span className="font-mono text-[10px] uppercase tracking-[0.12em] text-muted">
                  {ticket.train.code}
                </span>
              </div>

              <div className="mt-5 flex items-end justify-between gap-4">
                <div>
                  <p className="font-display text-[52px] leading-[0.85] sm:text-[64px]">
                    {ticket.origin.code}
                  </p>
                  <p className="mt-2 text-xs font-medium">{ticket.origin.name}</p>
                  <p className="text-[10px] text-muted">{ticket.origin.city}</p>
                  <p className="mt-2 font-mono text-lg">{formatTime(ticket.departure_at)}</p>
                </div>

                <div className="flex flex-1 flex-col items-center pb-4">
                  <span className="font-mono text-[10px] uppercase tracking-[0.12em] text-muted">
                    {Math.floor(durationMinutes / 60)} jam {durationMinutes % 60} menit
                  </span>
                  <div className="mt-2 flex w-full items-center gap-2">
                    <span className="h-1.5 w-1.5 rounded-full bg-ink/30" />
                    <span className="h-px flex-1 border-t border-dashed border-ink/20" />
                    <TrainIcon className="h-4 w-4 text-teal" />
                    <span className="h-px flex-1 border-t border-dashed border-ink/20" />
                    <span className="h-1.5 w-1.5 rounded-full bg-amber" />
                  </div>
                  <p className="mt-2 text-[10px] text-muted">{formatDateLong(ticket.departure_at)}</p>
                </div>

                <div className="text-right">
                  <p className="font-display text-[52px] leading-[0.85] sm:text-[64px]">
                    {ticket.destination.code}
                  </p>
                  <p className="mt-2 text-xs font-medium">{ticket.destination.name}</p>
                  <p className="text-[10px] text-muted">{ticket.destination.city}</p>
                  <p className="mt-2 font-mono text-lg">{formatTime(ticket.arrival_at)}</p>
                </div>
              </div>
            </div>

            <div className="perforation my-6 border-t border-dashed border-line" />

            <div className="grid gap-6 px-6 pb-8 sm:grid-cols-[1.1fr_0.9fr] sm:px-9">
              <div>
                <div className="grid grid-cols-2 gap-x-5 gap-y-4">
                  <div>
                    <p className="text-[9px] uppercase tracking-[0.16em] text-muted">Penumpang</p>
                    <p className="mt-1 text-sm font-semibold">{ticket.passenger.name}</p>
                    <p className="font-mono text-[10px] text-muted">
                      {maskId(ticket.passenger.id_number)}
                    </p>
                  </div>
                  <div>
                    <p className="text-[9px] uppercase tracking-[0.16em] text-muted">Kursi</p>
                    <p className="mt-1 inline-flex items-center gap-1.5 text-sm font-semibold">
                      <SeatIcon className="h-4 w-4 text-teal" /> {ticket.seat.number}
                    </p>
                    <p className="text-[10px] text-muted">
                      {ticket.seat.coach} · {classLabel(ticket.seat.class)}
                    </p>
                  </div>
                  <div>
                    <p className="text-[9px] uppercase tracking-[0.16em] text-muted">Kode pesanan</p>
                    <p className="mt-1 font-mono text-sm">{ticket.booking_code}</p>
                  </div>
                  <div>
                    <p className="text-[9px] uppercase tracking-[0.16em] text-muted">Total dibayar</p>
                    <p className="mt-1 text-sm font-semibold">{formatRupiah(ticket.total_price)}</p>
                  </div>
                </div>

                <div className="mt-6 rounded-xl bg-cream/70 px-4 py-3 text-[10px] leading-relaxed text-muted">
                  <p className="flex items-start gap-2">
                    <ShieldIcon className="mt-0.5 h-3.5 w-3.5 flex-none text-teal" />
                    Tunjukkan QR di gate keberangkatan. Tiket sah hanya untuk perjalanan dan
                    penumpang yang tertera. Bawa identitas asli.
                  </p>
                </div>
              </div>

              <div className="flex flex-col items-center justify-center rounded-2xl border border-line bg-cream/50 p-4">
                <p className="mb-3 font-mono text-[9px] uppercase tracking-[0.18em] text-muted">
                  scan di gate
                </p>
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={ticket.qr_url}
                  alt={`QR code tiket ${ticket.code}`}
                  width={168}
                  height={168}
                  className={`h-[168px] w-[168px] rounded-lg bg-white p-1.5 ${ticket.valid ? "" : "opacity-40 grayscale"}`}
                />
                <p className="mt-3 font-mono text-[10px] tracking-[0.08em] text-muted">
                  {ticket.code}
                </p>
              </div>
            </div>

            <div
              className="h-8 w-full opacity-[0.85]"
              style={{
                backgroundImage:
                  "repeating-linear-gradient(90deg, var(--color-ink) 0 2px, transparent 2px 4px, var(--color-ink) 4px 5px, transparent 5px 9px, var(--color-ink) 9px 12px, transparent 12px 14px)",
              }}
              aria-hidden="true"
            />
          </article>

          <div className="no-print mt-6 flex flex-wrap items-center justify-between gap-3 text-[11px] text-muted">
            <p className="inline-flex items-center gap-1.5">
              <TicketIcon className="h-3.5 w-3.5" />
              E-tiket diterbitkan {new Intl.DateTimeFormat("id-ID", {
                dateStyle: "medium",
                timeStyle: "short",
                timeZone: "Asia/Jakarta",
              }).format(new Date(ticket.issued_at))}{" "}
              WIB
            </p>
            <Link href="/search" className="font-semibold text-ink hover:text-teal">
              Pesan perjalanan lain →
            </Link>
          </div>

          <div className="no-print mt-4 flex items-center justify-center gap-2 text-[10px] text-muted/70">
            <QrIcon className="h-3.5 w-3.5" />
            QR dibuat di server dari kode tiket unik — tidak pernah mengekspos ID internal.
          </div>
        </div>
      </div>
    </div>
  );
}
