"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";

import { useAuth } from "@/components/auth-provider";
import {
  ArrowLeftIcon,
  ArrowRightIcon,
  CheckCircleIcon,
  InfoIcon,
  LockIcon,
  SeatIcon,
  ShieldIcon,
  TrainIcon,
} from "@/components/icons";
import { ClassBadge, FieldHint, Spinner } from "@/components/ui";
import { api, ApiError } from "@/lib/api";
import {
  classLabel,
  formatDateHeading,
  formatDurationShort,
  formatRupiah,
  formatTime,
} from "@/lib/format";
import type { Coach, Seat, SeatMap } from "@/lib/types";

export function SeatBooking({ initialSeatMap }: { initialSeatMap: SeatMap }) {
  const router = useRouter();
  const { token, ready, signOut } = useAuth();

  const [seatMap, setSeatMap] = useState<SeatMap>(initialSeatMap);
  const schedule = seatMap.schedule;

  const defaultCoach = useMemo(() => {
    const withAvailable = seatMap.coaches.find((coach) =>
      coach.seats.some((seat) => seat.status === "available"),
    );
    return withAvailable?.id ?? seatMap.coaches[0]?.id ?? "";
  }, [seatMap]);

  const [coachId, setCoachId] = useState(defaultCoach);
  const [selectedSeat, setSelectedSeat] = useState<Seat | null>(null);
  const [name, setName] = useState("");
  const [idNumber, setIdNumber] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [validation, setValidation] = useState<{ name?: string; idNumber?: string }>({});
  const [submitting, setSubmitting] = useState(false);
  const [refreshing, setRefreshing] = useState(false);

  const activeCoach = seatMap.coaches.find((coach) => coach.id === coachId) ?? seatMap.coaches[0];
  const travelDate = formatDateHeading(
    new Intl.DateTimeFormat("en-CA", {
      timeZone: "Asia/Jakarta",
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
    }).format(new Date(schedule.departure_at)),
  );

  function selectSeat(seat: Seat) {
    if (seat.status !== "available") {
      setError("Kursi itu sudah tidak tersedia. Pilih kursi lain.");
      return;
    }
    setSelectedSeat(seat);
    setError(null);
  }

  async function refreshSeatMap() {
    setRefreshing(true);
    try {
      const latest = await api.seatMap(schedule.id);
      setSeatMap(latest);
      if (selectedSeat) {
        const stillAvailable = latest.coaches
          .flatMap((coach) => coach.seats)
          .some((seat) => seat.id === selectedSeat.id && seat.status === "available");
        if (!stillAvailable) setSelectedSeat(null);
      }
    } catch {
      // Non-fatal: the user can still retry booking.
    } finally {
      setRefreshing(false);
    }
  }

  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);

    if (!selectedSeat) {
      setError("Pilih satu kursi terlebih dahulu.");
      return;
    }

    if (!ready) return;
    if (!token) {
      router.push(`/login?next=${encodeURIComponent(`/schedules/${schedule.id}`)}`);
      return;
    }

    const nextValidation: { name?: string; idNumber?: string } = {};
    if (name.trim().length < 2) nextValidation.name = "Nama minimal 2 karakter.";
    if (idNumber.trim().length < 6) {
      nextValidation.idNumber = "Nomor identitas minimal 6 karakter (NIK/KTP atau paspor).";
    }
    setValidation(nextValidation);
    if (Object.keys(nextValidation).length > 0) return;

    setSubmitting(true);
    try {
      const booking = await api.createBooking(token, {
        schedule_id: schedule.id,
        seat_id: selectedSeat.id,
        passenger: { name: name.trim(), id_number: idNumber.trim() },
      });
      router.push(`/payment/${booking.id}?new=1`);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 401) {
          signOut();
          router.push(`/login?next=${encodeURIComponent(`/schedules/${schedule.id}`)}`);
          return;
        }
        setError(err.message);
        if (err.code === "SEAT_TAKEN" || err.code === "SEAT_NOT_IN_SCHEDULE") {
          setSelectedSeat(null);
          void refreshSeatMap();
        }
      } else {
        setError("Tidak bisa membuat pesanan. Coba lagi.");
      }
    } finally {
      setSubmitting(false);
    }
  }

  const searchHref = `/search?origin=${schedule.origin.code}&destination=${schedule.destination.code}&date=${new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Jakarta",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(new Date(schedule.departure_at))}`;

  return (
    <div className="container-page py-8">
      <Link
        href={searchHref}
        className="inline-flex items-center gap-2 text-xs font-semibold text-muted transition hover:text-ink"
      >
        <ArrowLeftIcon className="h-3.5 w-3.5" /> Kembali ke hasil pencarian
      </Link>

      <header className="relative mt-4 overflow-hidden rounded-[2rem] bg-ink px-6 py-7 text-cream sm:px-8">
        <div className="pointer-events-none absolute -right-20 -top-24 h-64 w-64 rounded-full bg-teal/25 blur-3xl" />
        <div className="relative flex flex-wrap items-start justify-between gap-6">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <span className="inline-flex items-center gap-1.5 rounded-full border border-cream/15 bg-cream/[0.05] px-3 py-1 text-[10px] font-semibold uppercase tracking-[0.14em] text-cream/70">
                <TrainIcon className="h-3.5 w-3.5 text-amber" /> {schedule.train.name}
              </span>
              <span className="rounded-full border border-cream/15 px-2.5 py-1 text-[10px] uppercase tracking-[0.12em] text-cream/50">
                {classLabel(schedule.train.class)}
              </span>
            </div>

            <div className="mt-5 flex items-end gap-4 sm:gap-7">
              <div>
                <p className="font-display text-[42px] leading-[0.9] sm:text-[52px]">
                  {schedule.origin.code}
                </p>
                <p className="mt-1.5 text-[11px] text-cream/55">{schedule.origin.name}</p>
                <p className="mt-0.5 font-mono text-sm text-cream/90">
                  {formatTime(schedule.departure_at)}
                </p>
              </div>
              <div className="flex flex-1 flex-col items-center pb-2">
                <span className="font-mono text-[10px] text-cream/40">
                  {formatDurationShort(schedule.duration_minutes)}
                </span>
                <div className="mt-1.5 flex w-full items-center gap-2">
                  <span className="h-px flex-1 border-t border-dashed border-cream/25" />
                  <TrainIcon className="h-4 w-4 text-amber" />
                  <span className="h-px flex-1 border-t border-dashed border-cream/25" />
                </div>
                <span className="mt-1.5 text-[10px] text-cream/40">langsung</span>
              </div>
              <div className="text-right">
                <p className="font-display text-[42px] leading-[0.9] sm:text-[52px]">
                  {schedule.destination.code}
                </p>
                <p className="mt-1.5 text-[11px] text-cream/55">{schedule.destination.name}</p>
                <p className="mt-0.5 font-mono text-sm text-cream/90">
                  {formatTime(schedule.arrival_at)}
                </p>
              </div>
            </div>

            <p className="mt-5 text-xs text-cream/50">
              {travelDate} · {schedule.origin.city} → {schedule.destination.city}
            </p>
          </div>

          <div className="rounded-2xl border border-cream/10 bg-cream/[0.05] px-4 py-3 text-right backdrop-blur-sm">
            <p className="text-[9px] uppercase tracking-[0.16em] text-cream/40">Harga per kursi</p>
            <p className="mt-1 text-xl font-semibold text-amber">{formatRupiah(schedule.price)}</p>
            <p className="mt-1 text-[10px] text-cream/40">
              {schedule.available_seats} dari {schedule.total_seats} kursi tersedia
            </p>
          </div>
        </div>
      </header>

      <div className="mt-6 grid items-start gap-6 lg:grid-cols-[1fr_370px]">
        <section className="card overflow-hidden">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-5 py-4">
            <div>
              <h2 className="text-sm font-semibold">Pilih kursimu</h2>
              <p className="text-[11px] text-muted">
                Klik satu kursi yang tersedia, lalu isi data penumpang di samping.
              </p>
            </div>
            <button
              type="button"
              onClick={refreshSeatMap}
              disabled={refreshing}
              className="btn-ghost text-[11px]"
            >
              {refreshing ? <Spinner className="h-3.5 w-3.5" /> : null}
              <span className="hidden sm:inline">Segarkan</span>
              <span className="sm:hidden">{refreshing ? "Memuat…" : "Muat ulang"}</span>
            </button>
          </div>

          <div className="flex gap-2 overflow-x-auto border-b border-line bg-cream/40 px-5 py-3">
            {seatMap.coaches.map((coach) => {
              const available = coach.seats.filter((seat) => seat.status === "available").length;
              const active = coach.id === activeCoach?.id;
              return (
                <button
                  key={coach.id}
                  type="button"
                  onClick={() => {
                    setCoachId(coach.id);
                    if (selectedSeat && !coach.seats.some((seat) => seat.id === selectedSeat.id)) {
                      setSelectedSeat(null);
                    }
                  }}
                  className={`flex min-w-[110px] flex-col items-start rounded-xl border px-3 py-2 text-left transition ${
                    active
                      ? "border-ink bg-ink text-cream"
                      : "border-line bg-paper text-ink-soft hover:border-teal/40"
                  }`}
                >
                  <span className="font-mono text-[11px] font-semibold">{coach.code}</span>
                  <span className={`text-[10px] ${active ? "text-cream/55" : "text-muted"}`}>
                    {available} kursi tersedia
                  </span>
                </button>
              );
            })}
          </div>

          {activeCoach ? (
            <SeatCoach coach={activeCoach} selectedSeatId={selectedSeat?.id ?? null} onSelect={selectSeat} />
          ) : (
            <p className="px-5 py-16 text-center text-sm text-muted">
              Belum ada data kursi untuk jadwal ini.
            </p>
          )}

          <div className="flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-line bg-cream/40 px-5 py-4 text-[11px] text-muted">
            <span className="inline-flex items-center gap-2">
              <span className="h-4 w-4 rounded-md border border-sand-deep bg-paper" /> Tersedia
            </span>
            <span className="inline-flex items-center gap-2">
              <span className="h-4 w-4 rounded-md border border-amber bg-amber" /> Dipilih
            </span>
            <span className="inline-flex items-center gap-2">
              <span className="seat-held h-4 w-4 rounded-md" /> Ditahan
            </span>
            <span className="inline-flex items-center gap-2">
              <span className="h-4 w-4 rounded-md border border-ink/10 bg-ink/10" /> Terisi
            </span>
            <span className="ml-auto inline-flex items-center gap-1.5 text-muted/80">
              <InfoIcon className="h-3.5 w-3.5" /> Denah mengikuti gerbong fisik
            </span>
          </div>
        </section>

        <aside className="lg:sticky lg:top-24">
          <form onSubmit={submit} className="card p-5">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold">Ringkasan pesanan</h2>
              <span className="inline-flex items-center gap-1.5 rounded-full bg-teal/10 px-2.5 py-1 text-[10px] font-semibold text-teal">
                <LockIcon className="h-3 w-3" /> Hold 15 menit
              </span>
            </div>

            <div className="mt-4 rounded-2xl border border-dashed border-line bg-cream/50 p-4">
              {selectedSeat ? (
                <div className="flex items-center gap-3">
                  <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-amber text-ink">
                    <SeatIcon className="h-6 w-6" />
                  </div>
                  <div>
                    <p className="font-display text-2xl leading-none">
                      Kursi {selectedSeat.number}
                    </p>
                    <p className="mt-1 text-[11px] text-muted">
                      {activeCoach?.code} · {classLabel(activeCoach?.class ?? "")}
                    </p>
                  </div>
                  <button
                    type="button"
                    onClick={() => setSelectedSeat(null)}
                    className="ml-auto text-[11px] font-semibold text-muted underline-offset-2 hover:text-clay hover:underline"
                  >
                    Ganti
                  </button>
                </div>
              ) : (
                <div className="flex items-center gap-3 text-muted">
                  <div className="flex h-10 w-10 items-center justify-center rounded-xl border border-dashed border-line">
                    <SeatIcon className="h-5 w-5" />
                  </div>
                  <p className="text-xs">Belum ada kursi dipilih. Klik kursi di denah.</p>
                </div>
              )}
            </div>

            <div className="mt-5 space-y-3">
              <div>
                <label htmlFor="passenger-name" className="label">
                  Nama penumpang
                </label>
                <input
                  id="passenger-name"
                  className="input"
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  placeholder="Sesuai KTP / paspor"
                  autoComplete="name"
                  maxLength={80}
                />
                {validation.name ? (
                  <p className="mt-1 text-[11px] text-clay">{validation.name}</p>
                ) : null}
              </div>

              <div>
                <label htmlFor="passenger-id" className="label">
                  Nomor identitas
                </label>
                <input
                  id="passenger-id"
                  className="input font-mono"
                  value={idNumber}
                  onChange={(event) => setIdNumber(event.target.value.replace(/[^0-9A-Za-z]/g, ""))}
                  placeholder="NIK 16 digit atau nomor paspor"
                  inputMode="text"
                  maxLength={32}
                />
                {validation.idNumber ? (
                  <p className="mt-1 text-[11px] text-clay">{validation.idNumber}</p>
                ) : (
                  <FieldHint>Data ini muncul di e-tiket dan dipakai saat pemeriksaan.</FieldHint>
                )}
              </div>
            </div>

            <div className="mt-5 space-y-2 border-t border-line pt-4 text-sm">
              <div className="flex items-center justify-between text-muted">
                <span>Harga tiket</span>
                <span className="font-medium text-ink">{formatRupiah(schedule.price)}</span>
              </div>
              <div className="flex items-center justify-between text-muted">
                <span>Biaya layanan</span>
                <span className="font-medium text-teal">Gratis</span>
              </div>
              <div className="flex items-center justify-between pt-2">
                <span className="font-semibold">Total</span>
                <span className="text-xl font-semibold">{formatRupiah(schedule.price)}</span>
              </div>
            </div>

            {error ? (
              <div className="mt-4 rounded-xl border border-clay/20 bg-clay/[0.06] px-3 py-2.5 text-[11px] leading-relaxed text-clay">
                {error}
              </div>
            ) : null}

            <button
              type="submit"
              disabled={submitting || !selectedSeat || !ready}
              className="btn-amber mt-4 w-full gap-2 py-3.5"
            >
              {submitting ? (
                <>
                  <Spinner className="h-4 w-4" /> Menahan kursi…
                </>
              ) : (
                <>
                  {!selectedSeat
                    ? "Pilih kursi dulu"
                    : token
                      ? "Tahan kursi & lanjut bayar"
                      : "Masuk untuk lanjut"}
                  <ArrowRightIcon className="h-4 w-4" />
                </>
              )}
            </button>

            <div className="mt-3 flex items-start gap-2 text-[10px] leading-relaxed text-muted">
              <ShieldIcon className="mt-0.5 h-3.5 w-3.5 flex-none text-teal" />
              <p>
                Kursi langsung dikunci untukmu selama 15 menit. Kalau pembayaran belum selesai,
                kursi dilepas otomatis agar tidak tertahan.
              </p>
            </div>

            <div className="mt-4 flex items-center gap-2 rounded-xl bg-cream/60 px-3 py-2 text-[10px] text-muted">
              <CheckCircleIcon className="h-3.5 w-3.5 flex-none text-teal" />
              Bisa refund sebelum jadwal keberangkatan.
            </div>
          </form>
        </aside>
      </div>
    </div>
  );
}

function SeatCoach({
  coach,
  selectedSeatId,
  onSelect,
}: {
  coach: Coach;
  selectedSeatId: string | null;
  onSelect: (seat: Seat) => void;
}) {
  const rows = Array.from({ length: coach.rows }, (_, index) => index + 1);

  return (
    <div className="px-4 py-6 sm:px-8 sm:py-8">
      <div className="mx-auto max-w-[440px]">
        <div className="mb-4 flex items-center justify-between text-[10px] uppercase tracking-[0.16em] text-muted">
          <span className="inline-flex items-center gap-1.5">
            <ClassBadge value={coach.class} />
          </span>
          <span className="inline-flex items-center gap-1 text-teal">
            <ArrowLeftIcon className="h-3 w-3 rotate-90" /> Depan kereta
          </span>
        </div>

        <div className="relative overflow-hidden rounded-[2rem] border border-line bg-cream/50 px-4 py-6 sm:px-8">
          <div className="pointer-events-none absolute left-1/2 top-0 h-10 w-40 -translate-x-1/2 rounded-b-[2rem] border border-t-0 border-line bg-paper/70" />
          <div className="relative mx-auto max-w-[340px] space-y-2 pt-4">
            {rows.map((row) => {
              const rowSeats = coach.seats
                .filter((seat) => seat.row === row)
                .sort((a, b) => a.col - b.col);
              return (
                <div key={row} className="flex items-center gap-2">
                  <span className="w-4 text-right font-mono text-[9px] text-muted/70">{row}</span>
                  <div className="flex flex-1 items-center justify-center gap-1.5 sm:gap-2">
                    {rowSeats.map((seat) => {
                      const isSelected = seat.id === selectedSeatId;
                      const gapBefore = seat.col === coach.aisle_after + 1;
                      return (
                        <span key={seat.id} className={gapBefore ? "ml-3 sm:ml-5" : ""}>
                          <button
                            type="button"
                            onClick={() => onSelect(seat)}
                            disabled={seat.status !== "available"}
                            aria-pressed={isSelected}
                            aria-label={`Kursi ${seat.number}, ${seat.status === "available" ? "tersedia" : seat.status === "held" ? "sedang ditahan" : "sudah terisi"}`}
                            title={`Kursi ${seat.number} · ${seat.position === "window" ? "jendela" : seat.position === "aisle" ? "lorong" : "tengah"}`}
                            className={`flex h-10 w-10 items-center justify-center rounded-t-xl rounded-b-md border-b-[3px] text-[10px] font-semibold transition-all sm:h-11 sm:w-11 sm:text-[11px] ${
                              isSelected
                                ? "seat-selected"
                                : seat.status === "available"
                                  ? "seat-available"
                                  : seat.status === "held"
                                    ? "seat-held"
                                    : "seat-booked"
                            }`}
                          >
                            {seat.number.replace(String(seat.row), "")}
                          </button>
                        </span>
                      );
                    })}
                  </div>
                  <span className="w-4 font-mono text-[9px] text-muted/40">{row}</span>
                </div>
              );
            })}
          </div>

          <div className="mt-6 flex items-center justify-center gap-2 text-[10px] uppercase tracking-[0.16em] text-muted/70">
            <span className="h-px w-10 bg-line" /> Pintu keluar <span className="h-px w-10 bg-line" />
          </div>
        </div>

        <p className="mt-4 text-center text-[10px] leading-relaxed text-muted">
          Huruf menunjukkan posisi kursi. Kursi jendela ditandai A dan D/E.
        </p>
      </div>
    </div>
  );
}
