"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";

import { useAuth } from "@/components/auth-provider";
import {
  AlertIcon,
  ArrowLeftIcon,
  ArrowRightIcon,
  CheckCircleIcon,
  CreditCardIcon,
  LockIcon,
  QrIcon,
  ShieldIcon,
  TicketIcon,
  TrainIcon,
} from "@/components/icons";
import { Spinner, StatusBadge } from "@/components/ui";
import { api, ApiError } from "@/lib/api";
import {
  classLabel,
  formatDateLong,
  formatRupiah,
  formatTime,
  maskId,
} from "@/lib/format";
import type { Booking, PaymentDTO } from "@/lib/types";
import { useCountdown } from "@/lib/use-countdown";

export function PaymentClient({ bookingId }: { bookingId: string }) {
  const router = useRouter();
  const { token, ready, signOut } = useAuth();

  const [booking, setBooking] = useState<Booking | null>(null);
  const [payment, setPayment] = useState<PaymentDTO | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [invoiceError, setInvoiceError] = useState<string | null>(null);
  const [invoiceAttempt, setInvoiceAttempt] = useState(0);
  const [paying, setPaying] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [justBooked, setJustBooked] = useState(false);

  const loadBooking = useCallback(async () => {
    if (!token) return;
    try {
      const latest = await api.booking(token, bookingId);
      setBooking(latest);
      setError(null);
      if (latest.status === "paid" && latest.ticket) {
        router.replace(`/tickets/${latest.ticket.code}`);
      }
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        signOut();
        router.replace(`/login?next=${encodeURIComponent(`/payment/${bookingId}`)}`);
        return;
      }
      setError(
        err instanceof ApiError ? err.message : "Tidak bisa memuat detail pesanan.",
      );
    } finally {
      setLoading(false);
    }
  }, [bookingId, router, signOut, token]);

  useEffect(() => {
    if (!ready) return;
    if (!token) {
      router.replace(`/login?next=${encodeURIComponent(`/payment/${bookingId}`)}`);
      return;
    }
    void loadBooking();
  }, [bookingId, loadBooking, ready, router, token]);

  useEffect(() => {
    setJustBooked(new URLSearchParams(window.location.search).get("new") === "1");
  }, []);

  // Create the invoice once the pending booking is known. The endpoint is
  // idempotent, so a refresh or a double click cannot create two invoices.
  // `invoiceAttempt` lets the UI retry after a provider/network failure without
  // a full page reload.
  useEffect(() => {
    if (!token || !booking || booking.status !== "pending" || payment) return;

    let cancelled = false;
    setInvoiceError(null);
    api
      .payBooking(token, booking.id)
      .then((result) => {
        if (!cancelled) setPayment(result);
      })
      .catch((err) => {
        if (cancelled) return;
        if (err instanceof ApiError && (err.code === "BOOKING_EXPIRED" || err.code === "BOOKING_ALREADY_PAID")) {
          void loadBooking();
          return;
        }
        setInvoiceError(
          err instanceof ApiError ? err.message : "Gagal membuat tagihan pembayaran.",
        );
      });

    return () => {
      cancelled = true;
    };
  }, [booking?.id, booking?.status, invoiceAttempt, loadBooking, payment, token]);

  // Poll while the booking is pending: the Xendit webhook (or mock pay) flips
  // the state server-side, then this page redirects to the e-ticket.
  useEffect(() => {
    if (!token || booking?.status !== "pending") return;
    const timer = window.setInterval(() => {
      void loadBooking();
    }, 4000);
    return () => window.clearInterval(timer);
  }, [booking?.status, loadBooking, token]);

  const countdown = useCountdown(booking?.expires_at);

  async function mockPay() {
    if (!token || !booking) return;
    setPaying(true);
    setActionError(null);
    try {
      await api.mockPay(token, booking.id);
      await loadBooking();
    } catch (err) {
      setActionError(
        err instanceof ApiError ? err.message : "Simulasi pembayaran gagal.",
      );
    } finally {
      setPaying(false);
    }
  }

  async function cancelBooking() {
    if (!token || !booking) return;
    const confirmed = window.confirm(
      "Batalkan pesanan ini? Kursimu akan dilepas dan bisa dipesan orang lain.",
    );
    if (!confirmed) return;
    setCancelling(true);
    setActionError(null);
    try {
      const updated = await api.cancelBooking(token, booking.id);
      setBooking(updated);
    } catch (err) {
      setActionError(
        err instanceof ApiError ? err.message : "Tidak bisa membatalkan pesanan.",
      );
    } finally {
      setCancelling(false);
    }
  }

  if (loading) {
    return (
      <div className="container-page py-14">
        <div className="skeleton mx-auto h-[420px] max-w-4xl rounded-3xl" />
      </div>
    );
  }

  if (error || !booking) {
    return (
      <div className="container-page py-16">
        <div className="mx-auto max-w-lg rounded-3xl border border-clay/20 bg-clay/[0.05] p-8 text-center">
          <AlertIcon className="mx-auto h-8 w-8 text-clay" />
          <h1 className="mt-4 font-display text-3xl">Pesanan tidak bisa dimuat</h1>
          <p className="mt-2 text-sm text-muted">{error ?? "Pesanan tidak ditemukan."}</p>
          <div className="mt-6 flex justify-center gap-2">
            <button type="button" onClick={() => void loadBooking()} className="btn-primary">
              Coba lagi
            </button>
            <Link href="/orders" className="btn-outline">
              Pesanan saya
            </Link>
          </div>
        </div>
      </div>
    );
  }

  const isPending = booking.status === "pending" && !countdown.expired;
  const isExpired = booking.status === "expired" || (booking.status === "pending" && countdown.expired);
  const isCancelled = booking.status === "cancelled";

  return (
    <div className="container-page py-8">
      <Link
        href="/orders"
        className="inline-flex items-center gap-2 text-xs font-semibold text-muted transition hover:text-ink"
      >
        <ArrowLeftIcon className="h-3.5 w-3.5" /> Semua pesanan
      </Link>

      <div className="mt-4 grid items-start gap-6 lg:grid-cols-[1fr_390px]">
        <div className="space-y-5">
          <header className="relative overflow-hidden rounded-[2rem] bg-ink px-6 py-7 text-cream sm:px-8">
            <div className="pointer-events-none absolute -right-16 -top-20 h-56 w-56 rounded-full bg-amber/20 blur-3xl" />
            <div className="relative grid gap-6 sm:grid-cols-[1fr_auto] sm:items-start">
              <div>
                <span className="eyebrow-light">
                  <LockIcon className="h-3.5 w-3.5" /> Menyelesaikan pembayaran
                </span>
                <h1 className="mt-3 font-display text-[clamp(2rem,4vw,2.9rem)] leading-none">
                  {isExpired
                    ? "Waktu menahan kursi habis"
                    : isCancelled
                      ? "Pesanan dibatalkan"
                      : "Kursi menunggumu"}
                </h1>
                <p className="mt-3 max-w-md text-xs leading-relaxed text-cream/55">
                  {isExpired
                    ? "Kursi sudah dilepas otomatis dan bisa dipesan orang lain. Silakan pesan ulang untuk mendapatkan kursi."
                    : isCancelled
                      ? "Pesanan ini sudah dibatalkan. E-tiket terkait tidak berlaku."
                      : "Selesaikan pembayaran sebelum hitungan mundur berakhir. E-tiket akan langsung diterbitkan setelah pembayaran diterima."}
                </p>
              </div>

              {isPending ? (
                <div className="rounded-2xl border border-cream/10 bg-cream/[0.06] px-5 py-4 text-center backdrop-blur-sm">
                  <p className="text-[9px] uppercase tracking-[0.18em] text-cream/45">
                    Sisa waktu
                  </p>
                  <p
                    className={`mt-1 font-mono text-4xl font-medium leading-none ${
                      countdown.urgent ? "text-amber" : "text-cream"
                    }`}
                  >
                    {countdown.remaining === null
                      ? "--:--"
                      : `${String(countdown.minutes).padStart(2, "0")}:${String(countdown.seconds).padStart(2, "0")}`}
                  </p>
                  <p className="mt-2 text-[9px] text-cream/40">kursi ditahan</p>
                </div>
              ) : null}
            </div>

            {justBooked && isPending ? (
              <div className="relative mt-5 inline-flex items-center gap-2 rounded-full bg-teal/20 px-3 py-1.5 text-[11px] text-cream">
                <CheckCircleIcon className="h-3.5 w-3.5 text-amber" />
                Kursi berhasil ditahan untukmu
              </div>
            ) : null}
          </header>

          <section className="card p-6">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold">Pembayaran</h2>
              <StatusBadge status={booking.status} />
            </div>

            {isExpired || isCancelled ? (
              <div className="mt-4 rounded-2xl border border-line bg-cream/60 p-6 text-center">
                <p className="text-sm text-muted">
                  {isExpired
                    ? "Pesanan kedaluwarsa sebelum pembayaran diterima."
                    : "Pesanan sudah dibatalkan, tidak ada pembayaran yang perlu diselesaikan."}
                </p>
                <Link href="/search" className="btn-primary mt-4 gap-2">
                  Cari jadwal lain <ArrowRightIcon className="h-4 w-4" />
                </Link>
              </div>
            ) : (
              <>
                {payment?.provider === "mock" || (!payment && booking.payment?.provider === "mock") ? (
                  <div className="mt-4 rounded-2xl border border-amber/30 bg-amber/[0.08] p-5">
                    <div className="flex items-start gap-3">
                      <span className="flex h-10 w-10 flex-none items-center justify-center rounded-xl bg-amber text-ink">
                        <CreditCardIcon className="h-5 w-5" />
                      </span>
                      <div>
                        <p className="text-sm font-semibold">Mode demo — Xendit disimulasikan</p>
                        <p className="mt-1 text-xs leading-relaxed text-muted">
                          API berjalan dengan <code className="font-mono text-[11px]">PAYMENT_PROVIDER=mock</code>.
                          Klik tombol di bawah untuk menandai pembayaran berhasil, persis seperti
                          callback Xendit. Set eksplisit{" "}
                          <code className="font-mono text-[11px]">PAYMENT_PROVIDER=xendit</code> untuk
                          invoice sandbox sungguhan.
                        </p>
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={() => void mockPay()}
                      disabled={paying || !isPending}
                      className="btn-amber mt-4 w-full gap-2 py-3.5"
                    >
                      {paying ? (
                        <>
                          <Spinner className="h-4 w-4" /> Memproses…
                        </>
                      ) : (
                        <>
                          <CheckCircleIcon className="h-4 w-4" /> Simulasikan pembayaran berhasil
                        </>
                      )}
                    </button>
                  </div>
                ) : payment?.invoice_url ? (
                  <div className="mt-4 rounded-2xl border border-line bg-cream/50 p-5">
                    <div className="flex items-center gap-3">
                      <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-ink text-cream">
                        <CreditCardIcon className="h-5 w-5" />
                      </span>
                      <div>
                        <p className="text-sm font-semibold">Invoice Xendit</p>
                        <p className="font-mono text-[11px] text-muted">
                          {payment.provider_ref}
                        </p>
                      </div>
                    </div>
                    <a
                      href={payment.invoice_url}
                      target="_blank"
                      rel="noreferrer"
                      className="btn-primary mt-4 w-full gap-2 py-3.5"
                    >
                      Buka halaman pembayaran <ArrowRightIcon className="h-4 w-4" />
                    </a>
                    <p className="mt-3 text-center text-[11px] text-muted">
                      Halaman ini otomatis berpindah ke e-tiket setelah pembayaran terkonfirmasi.
                    </p>
                  </div>
                ) : invoiceError ? null : (
                  <div className="mt-4 flex items-center gap-3 rounded-2xl border border-dashed border-line p-5 text-muted">
                    <Spinner className="h-4 w-4" />
                    <p className="text-xs">Menyiapkan tagihan pembayaran…</p>
                  </div>
                )}

                {invoiceError ? (
                  <div className="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-clay/20 bg-clay/[0.06] px-3 py-2 text-[11px] text-clay">
                    <span>{invoiceError}</span>
                    <button
                      type="button"
                      onClick={() => {
                        setInvoiceError(null);
                        setInvoiceAttempt((attempt) => attempt + 1);
                      }}
                      className="font-semibold underline underline-offset-2"
                    >
                      Coba buat tagihan lagi
                    </button>
                  </div>
                ) : null}

                {actionError ? (
                  <p className="mt-3 rounded-xl border border-clay/20 bg-clay/[0.06] px-3 py-2 text-[11px] text-clay">
                    {actionError}
                  </p>
                ) : null}

                <div className="mt-5 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                  <div className="flex items-center gap-2 text-[11px] text-muted">
                    <ShieldIcon className="h-4 w-4 text-teal" />
                    Pembayaran diproses dengan enkripsi dan webhook idempoten.
                  </div>
                  <button
                    type="button"
                    onClick={() => void cancelBooking()}
                    disabled={cancelling}
                    className="text-[11px] font-semibold text-muted underline-offset-2 hover:text-clay hover:underline"
                  >
                    {cancelling ? "Membatalkan…" : "Batalkan pesanan"}
                  </button>
                </div>
              </>
            )}
          </section>

          <section className="card p-6">
            <h2 className="text-sm font-semibold">Status perjalanan pesanan</h2>
            <ol className="mt-5 space-y-5">
              {[
                {
                  title: "Kursi dipilih",
                  description: `${booking.seat.number} · ${booking.seat.coach}`,
                  done: true,
                  active: false,
                },
                {
                  title: "Kursi ditahan",
                  description: isExpired
                    ? "Hold berakhir"
                    : `Berlaku sampai ${new Intl.DateTimeFormat("id-ID", { timeZone: "Asia/Jakarta", hour: "2-digit", minute: "2-digit" }).format(new Date(booking.expires_at))} WIB`,
                  done: true,
                  active: isPending,
                },
                {
                  title: "Pembayaran",
                  description: isPending ? "Menunggu pembayaran" : booking.status === "paid" ? "Diterima" : "Tidak dilanjutkan",
                  done: booking.status === "paid",
                  active: isPending,
                },
                {
                  title: "E-tiket terbit",
                  description: booking.ticket ? booking.ticket.code : "Setelah pembayaran",
                  done: Boolean(booking.ticket),
                  active: false,
                },
              ].map((step, index, array) => (
                <li key={step.title} className="flex gap-3">
                  <div className="flex flex-col items-center">
                    <span
                      className={`flex h-7 w-7 items-center justify-center rounded-full border text-[10px] font-semibold ${
                        step.done
                          ? "border-teal bg-teal text-cream"
                          : step.active
                            ? "border-amber bg-amber text-ink"
                            : "border-line bg-paper text-muted"
                      }`}
                    >
                      {step.done ? <CheckCircleIcon className="h-4 w-4" /> : index + 1}
                    </span>
                    {index < array.length - 1 ? <span className="mt-1 h-full w-px flex-1 bg-line" /> : null}
                  </div>
                  <div className="pb-1">
                    <p className={`text-sm font-semibold ${step.active ? "text-ink" : ""}`}>
                      {step.title}
                    </p>
                    <p className="text-[11px] text-muted">{step.description}</p>
                  </div>
                </li>
              ))}
            </ol>
          </section>
        </div>

        <aside className="lg:sticky lg:top-24">
          <div className="card overflow-hidden">
            <div className="border-b border-dashed border-line bg-cream/50 px-5 py-4">
              <div className="flex items-center gap-2">
                <TrainIcon className="h-4 w-4 text-teal" />
                <p className="text-sm font-semibold">{booking.schedule.train.name}</p>
              </div>
              <p className="mt-0.5 text-[11px] text-muted">
                {formatDateLong(booking.schedule.departure_at)}
              </p>
            </div>

            <div className="px-5 py-5">
              <div className="flex items-end justify-between gap-3">
                <div>
                  <p className="font-display text-4xl leading-none">
                    {booking.schedule.origin.code}
                  </p>
                  <p className="mt-1.5 font-mono text-sm">
                    {formatTime(booking.schedule.departure_at)}
                  </p>
                  <p className="mt-0.5 text-[10px] text-muted">{booking.schedule.origin.name}</p>
                </div>
                <div className="flex flex-1 flex-col items-center pb-2">
                  <div className="flex w-full items-center gap-1.5">
                    <span className="h-px flex-1 border-t border-dashed border-line" />
                    <TrainIcon className="h-3.5 w-3.5 text-teal/70" />
                    <span className="h-px flex-1 border-t border-dashed border-line" />
                  </div>
                  <span className="mt-1 text-[10px] text-muted">
                    {Math.floor(booking.schedule.duration_minutes / 60)}j{" "}
                    {booking.schedule.duration_minutes % 60}m
                  </span>
                </div>
                <div className="text-right">
                  <p className="font-display text-4xl leading-none">
                    {booking.schedule.destination.code}
                  </p>
                  <p className="mt-1.5 font-mono text-sm">
                    {formatTime(booking.schedule.arrival_at)}
                  </p>
                  <p className="mt-0.5 text-[10px] text-muted">
                    {booking.schedule.destination.name}
                  </p>
                </div>
              </div>

              <dl className="mt-5 space-y-2.5 border-t border-line pt-4 text-[12px]">
                <div className="flex justify-between gap-4">
                  <dt className="text-muted">Penumpang</dt>
                  <dd className="text-right font-medium">{booking.passenger.name}</dd>
                </div>
                <div className="flex justify-between gap-4">
                  <dt className="text-muted">Identitas</dt>
                  <dd className="font-mono text-[11px]">{maskId(booking.passenger.id_number)}</dd>
                </div>
                <div className="flex justify-between gap-4">
                  <dt className="text-muted">Kursi</dt>
                  <dd className="font-medium">
                    {booking.seat.number} · {booking.seat.coach}
                  </dd>
                </div>
                <div className="flex justify-between gap-4">
                  <dt className="text-muted">Kelas</dt>
                  <dd className="font-medium">{classLabel(booking.seat.class)}</dd>
                </div>
                <div className="flex justify-between gap-4">
                  <dt className="text-muted">Kode pesanan</dt>
                  <dd className="font-mono text-[11px]">{booking.code}</dd>
                </div>
              </dl>

              <div className="mt-4 flex items-center justify-between border-t border-line pt-4">
                <span className="text-sm font-semibold">Total</span>
                <span className="text-xl font-semibold">{formatRupiah(booking.total_price)}</span>
              </div>

              {booking.ticket ? (
                <Link
                  href={`/tickets/${booking.ticket.code}`}
                  className="btn-outline mt-4 w-full gap-2"
                >
                  <QrIcon className="h-4 w-4" /> Lihat e-tiket
                </Link>
              ) : null}

              <p className="mt-4 flex items-start gap-1.5 text-[10px] leading-relaxed text-muted">
                <TicketIcon className="mt-0.5 h-3.5 w-3.5 flex-none" />
                E-tiket berisi QR unik yang ditunjukkan saat boarding. Jangan bagikan kode
                tiketmu.
              </p>
            </div>
          </div>
        </aside>
      </div>
    </div>
  );
}
