"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useState } from "react";

import { useAuth } from "./auth-provider";
import {
  ArrowRightIcon,
  CalendarIcon,
  ClockIcon,
  RefreshIcon,
  SeatIcon,
  TicketIcon,
  TrainIcon,
} from "./icons";
import { EmptyState, SkeletonCard, Spinner, StatusBadge } from "./ui";
import { api, ApiError } from "@/lib/api";
import {
  classLabel,
  formatDateShort,
  formatRupiah,
  formatTime,
} from "@/lib/format";
import type { Booking } from "@/lib/types";
import { useCountdown } from "@/lib/use-countdown";

type Filter = "all" | "pending" | "paid" | "closed";

export function OrdersClient() {
  const { token, ready, signOut } = useAuth();
  const [bookings, setBookings] = useState<Booking[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [filter, setFilter] = useState<Filter>("all");
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = useCallback(
    async (quiet = false) => {
      if (!token) return;
      if (!quiet) setLoading(true);
      try {
        const result = await api.bookings(token);
        setBookings(result.data);
        setError(null);
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          signOut();
          return;
        }
        setError(err instanceof ApiError ? err.message : "Tidak bisa memuat pesanan.");
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [signOut, token],
  );

  useEffect(() => {
    if (!ready) return;
    if (!token) {
      setLoading(false);
      return;
    }
    void load();
  }, [load, ready, token]);

  useEffect(() => {
    if (!token) return;
    const timer = window.setInterval(() => void load(true), 20_000);
    return () => window.clearInterval(timer);
  }, [load, token]);

  const filtered = useMemo(() => {
    if (filter === "all") return bookings;
    if (filter === "closed") {
      return bookings.filter((b) => b.status === "cancelled" || b.status === "expired");
    }
    return bookings.filter((b) => b.status === filter);
  }, [bookings, filter]);

  async function cancel(booking: Booking) {
    if (!token) return;
    const confirmed = window.confirm(
      `Batalkan pesanan ${booking.code}? Kursi akan dilepas dan tiket tidak berlaku.`,
    );
    if (!confirmed) return;
    setBusyId(booking.id);
    try {
      const updated = await api.cancelBooking(token, booking.id);
      setBookings((current) => current.map((item) => (item.id === booking.id ? updated : item)));
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Tidak bisa membatalkan pesanan.");
    } finally {
      setBusyId(null);
    }
  }

  if (!ready) {
    return (
      <div className="container-page space-y-4 py-12">
        <div className="skeleton h-10 w-56" />
        <SkeletonCard />
        <SkeletonCard />
      </div>
    );
  }

  if (!token) {
    return (
      <div className="container-page py-14">
        <EmptyState
          title="Masuk untuk melihat pesananmu"
          description="Riwayat pesanan, status pembayaran, dan e-tiket tersimpan di akunmu. Masuk dengan akun demo untuk mencoba."
          icon={<TicketIcon className="h-6 w-6" />}
          action={
            <div className="flex flex-wrap justify-center gap-2">
              <Link href="/login?next=%2Forders" className="btn-primary">
                Masuk
              </Link>
              <Link href="/register" className="btn-outline">
                Daftar gratis
              </Link>
            </div>
          }
        />
      </div>
    );
  }

  return (
    <div className="container-page py-10">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <span className="eyebrow">Akun</span>
          <h1 className="mt-2 font-display text-[clamp(2.2rem,4vw,3.2rem)] leading-none">
            Pesanan saya
          </h1>
          <p className="mt-2 text-sm text-muted">
            {bookings.length > 0
              ? `${bookings.length} pesanan tercatat di akun ini.`
              : "Semua perjalanan dan e-tiketmu ada di sini."}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => {
              setRefreshing(true);
              void load(true);
            }}
            className="btn-outline gap-2 bg-paper px-4 py-2 text-xs"
            disabled={refreshing}
          >
            {refreshing ? <Spinner className="h-3.5 w-3.5" /> : <RefreshIcon className="h-3.5 w-3.5" />}
            Segarkan
          </button>
          <Link href="/search" className="btn-primary gap-2 px-4 py-2 text-xs">
            Pesan tiket baru <ArrowRightIcon className="h-3.5 w-3.5" />
          </Link>
        </div>
      </div>

      <div className="mt-6 flex gap-2 overflow-x-auto pb-1">
        {[
          { value: "all" as Filter, label: "Semua" },
          { value: "pending" as Filter, label: "Menunggu bayar" },
          { value: "paid" as Filter, label: "Lunas" },
          { value: "closed" as Filter, label: "Selesai" },
        ].map((option) => {
          const count =
            option.value === "all"
              ? bookings.length
              : option.value === "closed"
                ? bookings.filter((b) => b.status === "cancelled" || b.status === "expired").length
                : bookings.filter((b) => b.status === option.value).length;
          return (
            <button
              key={option.value}
              type="button"
              onClick={() => setFilter(option.value)}
              className={`chip whitespace-nowrap ${filter === option.value ? "chip-active" : ""}`}
            >
              {option.label}
              <span className={filter === option.value ? "text-cream/60" : "text-muted"}>
                {count}
              </span>
            </button>
          );
        })}
      </div>

      {error ? (
        <div className="mt-4 rounded-xl border border-clay/20 bg-clay/[0.06] px-4 py-3 text-xs text-clay">
          {error}
        </div>
      ) : null}

      <div className="mt-6 space-y-4">
        {loading ? (
          <>
            <SkeletonCard />
            <SkeletonCard />
          </>
        ) : filtered.length === 0 ? (
          <EmptyState
            title={bookings.length === 0 ? "Belum ada pesanan" : "Tidak ada pesanan di filter ini"}
            description={
              bookings.length === 0
                ? "Mulai dengan mencari jadwal. Kursi yang kamu pilih akan ditahan 15 menit sampai pembayaran selesai."
                : "Coba pilih filter lain untuk melihat pesanan lainnya."
            }
            icon={<TrainIcon className="h-6 w-6" />}
            action={
              <Link href="/search" className="btn-primary gap-2">
                Cari tiket <ArrowRightIcon className="h-4 w-4" />
              </Link>
            }
          />
        ) : (
          filtered.map((booking) => (
            <OrderCard
              key={booking.id}
              booking={booking}
              busy={busyId === booking.id}
              onCancel={() => void cancel(booking)}
            />
          ))
        )}
      </div>
    </div>
  );
}

function OrderCard({
  booking,
  busy,
  onCancel,
}: {
  booking: Booking;
  busy: boolean;
  onCancel: () => void;
}) {
  const countdown = useCountdown(booking.status === "pending" ? booking.expires_at : null);
  const pendingExpired = booking.status === "pending" && countdown.expired;
  const upcoming = new Date(booking.schedule.departure_at).getTime() > Date.now();

  return (
    <article className="card overflow-hidden">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line bg-cream/40 px-5 py-3.5">
        <div className="flex flex-wrap items-center gap-3">
          <StatusBadge status={pendingExpired ? "expired" : booking.status} />
          <span className="font-mono text-[11px] text-muted">{booking.code}</span>
          <span className="text-[10px] text-muted/70">
            dibuat{" "}
            {new Intl.DateTimeFormat("id-ID", {
              day: "numeric",
              month: "short",
              timeZone: "Asia/Jakarta",
            }).format(new Date(booking.created_at))}
          </span>
        </div>
        {booking.status === "pending" && !pendingExpired ? (
          <p className="text-[11px] font-medium text-amber-deep">
            Bayar dalam{" "}
            <span className="font-mono">
              {countdown.remaining === null
                ? "--:--"
                : `${String(countdown.minutes).padStart(2, "0")}:${String(countdown.seconds).padStart(2, "0")}`}
            </span>
          </p>
        ) : null}
      </div>

      <div className="grid gap-5 p-5 sm:grid-cols-[1fr_auto] sm:p-6">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-cream text-teal">
              <TrainIcon className="h-4 w-4" />
            </span>
            <div>
              <p className="text-sm font-semibold leading-tight">{booking.schedule.train.name}</p>
              <p className="text-[10px] uppercase tracking-[0.1em] text-muted">
                {booking.schedule.train.code} · {classLabel(booking.seat.class)}
              </p>
            </div>
          </div>

          <div className="mt-4 flex items-end gap-3">
            <div>
              <p className="font-display text-3xl leading-none">
                {formatTime(booking.schedule.departure_at)}
              </p>
              <p className="mt-1 text-[11px] font-medium">{booking.schedule.origin.code}</p>
            </div>
            <div className="flex flex-1 items-center gap-2 pb-2">
              <span className="h-px flex-1 border-t border-dashed border-line" />
              <TrainIcon className="h-3.5 w-3.5 text-teal/60" />
              <span className="h-px flex-1 border-t border-dashed border-line" />
            </div>
            <div className="text-right">
              <p className="font-display text-3xl leading-none">
                {formatTime(booking.schedule.arrival_at)}
              </p>
              <p className="mt-1 text-[11px] font-medium">{booking.schedule.destination.code}</p>
            </div>
          </div>

          <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1.5 text-[11px] text-muted">
            <span className="inline-flex items-center gap-1.5">
              <CalendarIcon className="h-3.5 w-3.5" />
              {formatDateShort(booking.schedule.departure_at)}
            </span>
            <span className="inline-flex items-center gap-1.5">
              <SeatIcon className="h-3.5 w-3.5" /> {booking.seat.number} · {booking.seat.coach}
            </span>
            <span className="inline-flex items-center gap-1.5">
              <ClockIcon className="h-3.5 w-3.5" /> {booking.passenger.name}
            </span>
          </div>
        </div>

        <div className="flex flex-row items-end justify-between gap-3 border-t border-line pt-4 sm:w-[200px] sm:flex-col sm:items-end sm:border-l sm:border-t-0 sm:pl-5 sm:pt-0">
          <div className="text-left sm:text-right">
            <p className="text-[10px] uppercase tracking-[0.12em] text-muted">Total</p>
            <p className="text-lg font-semibold">{formatRupiah(booking.total_price)}</p>
          </div>

          <div className="flex flex-col items-stretch gap-2 sm:w-full">
            {booking.status === "pending" && !pendingExpired ? (
              <>
                <Link href={`/payment/${booking.id}`} className="btn-amber px-4 py-2.5 text-[12px]">
                  Lanjutkan bayar
                </Link>
                <button
                  type="button"
                  onClick={onCancel}
                  disabled={busy}
                  className="btn-ghost justify-center text-[11px] text-clay hover:bg-clay/[0.06]"
                >
                  {busy ? "Membatalkan…" : "Batalkan"}
                </button>
              </>
            ) : null}

            {booking.ticket && booking.status === "paid" ? (
              <Link href={`/tickets/${booking.ticket.code}`} className="btn-primary px-4 py-2.5 text-[12px]">
                Lihat e-tiket
              </Link>
            ) : null}

            {booking.status === "paid" && !booking.ticket ? (
              <Link href={`/payment/${booking.id}`} className="btn-outline px-4 py-2.5 text-[12px]">
                Cek status
              </Link>
            ) : null}

            {(booking.status === "cancelled" ||
              booking.status === "expired" ||
              pendingExpired) ? (
              <Link
                href={`/schedules/${booking.schedule.id}`}
                className="btn-outline px-4 py-2.5 text-[12px]"
              >
                {upcoming ? "Pesan ulang" : "Lihat jadwal"}
              </Link>
            ) : null}

            {booking.status === "paid" && booking.ticket && upcoming ? (
              <button
                type="button"
                onClick={onCancel}
                disabled={busy}
                className="btn-ghost justify-center text-[10px] text-muted hover:text-clay"
              >
                {busy ? "Memproses refund…" : "Batalkan & refund"}
              </button>
            ) : null}
          </div>
        </div>
      </div>
    </article>
  );
}
