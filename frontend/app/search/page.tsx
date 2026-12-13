import type { Metadata } from "next";
import Link from "next/link";

import { SearchForm } from "@/components/search-form";
import {
  ArrowRightIcon,
  CalendarIcon,
  ClockIcon,
  InfoIcon,
  MapPinIcon,
  RouteIcon,
  SeatIcon,
  TrainIcon,
} from "@/components/icons";
import { ClassBadge, EmptyState, ErrorState } from "@/components/ui";
import { api, ApiError } from "@/lib/api";
import {
  addDaysToInput,
  classLabel,
  formatDateHeading,
  formatDurationShort,
  formatRupiah,
  formatTime,
  todayJakarta,
  tomorrowJakarta,
} from "@/lib/format";
import type { Schedule, Station } from "@/lib/types";

export const dynamic = "force-dynamic";

type SearchParams = Record<string, string | string[] | undefined>;

function first(value: string | string[] | undefined): string {
  if (Array.isArray(value)) return value[0] ?? "";
  return value ?? "";
}

async function getStations(): Promise<Station[]> {
  try {
    return await api.stations();
  } catch {
    return [];
  }
}

export async function generateMetadata({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}): Promise<Metadata> {
  const params = await searchParams;
  const origin = first(params.origin).toUpperCase();
  const destination = first(params.destination).toUpperCase();
  const rawDate = first(params.date);
  const date = /^\d{4}-\d{2}-\d{2}$/.test(rawDate) ? rawDate : "";

  if (!origin || !destination) {
    return { title: "Cari tiket kereta" };
  }
  return {
    title: `Jadwal ${origin} → ${destination}${date ? ` · ${formatDateHeading(date)}` : ""}`,
    description: `Cari dan bandingkan jadwal kereta ${origin} ke ${destination}. Pilih kursi, tahan 15 menit, dan bayar dengan aman.`,
  };
}

export default async function SearchPage({
  searchParams,
}: {
  searchParams: Promise<SearchParams>;
}) {
  const params = await searchParams;
  const origin = first(params.origin).toUpperCase();
  const destination = first(params.destination).toUpperCase();
  const rawDate = first(params.date);
  const date = /^\d{4}-\d{2}-\d{2}$/.test(rawDate) ? rawDate : tomorrowJakarta();
  const travelClass = first(params.class);
  const sort = first(params.sort) || "departure";

  const stations = await getStations();
  const originStation = stations.find((station) => station.code === origin);
  const destinationStation = stations.find((station) => station.code === destination);
  const today = todayJakarta();

  let schedules: Schedule[] = [];
  let errorMessage: string | null = null;

  if (origin && destination) {
    try {
      const result = await api.searchSchedules({
        origin,
        destination,
        date,
        class: travelClass || undefined,
        sort,
      });
      schedules = result.data;
    } catch (error) {
      errorMessage =
        error instanceof ApiError
          ? error.message
          : "Tidak bisa memuat jadwal. Coba beberapa saat lagi.";
    }
  }

  const dateTabs = Array.from({ length: 7 }).map((_, index) => addDaysToInput(today, index));

  function hrefWith(overrides: Record<string, string | undefined>): string {
    const query = new URLSearchParams();
    query.set("origin", overrides.origin ?? origin);
    query.set("destination", overrides.destination ?? destination);
    query.set("date", overrides.date ?? date);
    const nextClass = overrides.class !== undefined ? overrides.class : travelClass;
    const nextSort = overrides.sort !== undefined ? overrides.sort : sort;
    if (nextClass) query.set("class", nextClass);
    if (nextSort && nextSort !== "departure") query.set("sort", nextSort);
    return `/search?${query.toString()}`;
  }

  return (
    <>
      <section className="relative overflow-hidden border-b border-line bg-sand/25 pb-8 pt-10">
        <div className="pointer-events-none absolute inset-0 rail-grid opacity-40" />
        <div className="container-page relative">
          <div className="flex flex-wrap items-end justify-between gap-4">
            <div>
              <span className="eyebrow">
                <RouteIcon className="h-3.5 w-3.5" /> Pencarian tiket
              </span>
              <h1 className="mt-2 font-display text-[clamp(2rem,4vw,3rem)] leading-none">
                {originStation && destinationStation ? (
                  <>
                    {originStation.city}{" "}
                    <span className="text-teal">→</span> {destinationStation.city}
                  </>
                ) : (
                  "Mau ke mana hari ini?"
                )}
              </h1>
              <p className="mt-2 text-sm text-muted">
                {formatDateHeading(date)} · harga sudah termasuk biaya layanan
              </p>
            </div>
            {originStation && destinationStation ? (
              <Link
                href={hrefWith({})}
                className="hidden items-center gap-2 rounded-full border border-line bg-paper px-4 py-2 text-xs font-semibold text-ink-soft hover:border-ink/30 sm:inline-flex"
              >
                <CalendarIcon className="h-3.5 w-3.5" />
                Ubah tanggal
              </Link>
            ) : null}
          </div>

          <div className="mt-7">
            <SearchForm
              key={`${origin}-${destination}-${date}`}
              stations={stations}
              initial={{ origin, destination, date }}
              variant="compact"
            />
          </div>
        </div>
      </section>

      {!origin || !destination ? (
        <section className="container-page py-14">
          <EmptyState
            title="Pilih stasiun dulu, ya"
            description="Masukkan stasiun asal dan tujuan pada form di atas. Kami akan menampilkan jadwal, sisa kursi, dan harga terbaik untuk tanggal yang kamu pilih."
            icon={<MapPinIcon className="h-6 w-6" />}
            action={
              <Link href="/#rute" className="btn-outline">
                Lihat rute populer
              </Link>
            }
          />
        </section>
      ) : (
        <section className="container-page py-8">
          <div className="mb-6 -mx-1 flex gap-2 overflow-x-auto px-1 pb-2">
            {dateTabs.map((tabDate, index) => {
              const active = tabDate === date;
              const weekday = new Intl.DateTimeFormat("id-ID", {
                weekday: "short",
                timeZone: "Asia/Jakarta",
              }).format(new Date(`${tabDate}T12:00:00+07:00`));
              const day = tabDate.slice(8, 10);
              const month = new Intl.DateTimeFormat("id-ID", {
                month: "short",
                timeZone: "Asia/Jakarta",
              }).format(new Date(`${tabDate}T12:00:00+07:00`));
              return (
                <Link
                  key={tabDate}
                  href={hrefWith({ date: tabDate })}
                  className={`flex min-w-[86px] flex-col items-center rounded-2xl border px-4 py-3 text-center transition ${
                    active
                      ? "border-ink bg-ink text-cream"
                      : "border-line bg-paper text-ink-soft hover:border-teal/40"
                  }`}
                >
                  <span
                    className={`text-[10px] font-semibold uppercase tracking-[0.12em] ${
                      active ? "text-cream/55" : "text-muted"
                    }`}
                  >
                    {index === 0 ? "Hari ini" : index === 1 ? "Besok" : weekday}
                  </span>
                  <span className="mt-0.5 text-lg font-semibold leading-none">{day}</span>
                  <span
                    className={`mt-0.5 text-[10px] ${active ? "text-cream/55" : "text-muted"}`}
                  >
                    {month}
                  </span>
                </Link>
              );
            })}
          </div>

          <div className="grid gap-8 lg:grid-cols-[240px_1fr]">
            <aside className="hidden lg:block">
              <div className="sticky top-24 space-y-6">
                <div className="rounded-2xl border border-line bg-paper p-4">
                  <p className="text-[11px] font-semibold uppercase tracking-[0.16em] text-muted">
                    Kelas
                  </p>
                  <div className="mt-3 space-y-1">
                    {[
                      { value: "", label: "Semua kelas" },
                      { value: "executive", label: "Eksekutif" },
                      { value: "business", label: "Bisnis" },
                      { value: "economy", label: "Ekonomi" },
                    ].map((option) => {
                      const active = travelClass === option.value;
                      return (
                        <Link
                          key={option.value || "all"}
                          href={hrefWith({ class: option.value })}
                          className={`flex items-center justify-between rounded-xl px-3 py-2 text-sm transition ${
                            active
                              ? "bg-ink text-cream"
                              : "text-ink-soft hover:bg-ink/[0.045]"
                          }`}
                        >
                          {option.label}
                          {active ? <span className="h-1.5 w-1.5 rounded-full bg-amber" /> : null}
                        </Link>
                      );
                    })}
                  </div>
                </div>

                <div className="rounded-2xl border border-line bg-paper p-4">
                  <p className="text-[11px] font-semibold uppercase tracking-[0.16em] text-muted">
                    Urutkan
                  </p>
                  <div className="mt-3 space-y-1">
                    {[
                      { value: "departure", label: "Keberangkatan" },
                      { value: "price", label: "Harga terendah" },
                      { value: "duration", label: "Tersingkat" },
                    ].map((option) => (
                      <Link
                        key={option.value}
                        href={hrefWith({ sort: option.value })}
                        className={`flex items-center justify-between rounded-xl px-3 py-2 text-sm transition ${
                          sort === option.value
                            ? "bg-ink text-cream"
                            : "text-ink-soft hover:bg-ink/[0.045]"
                        }`}
                      >
                        {option.label}
                        {sort === option.value ? (
                          <span className="h-1.5 w-1.5 rounded-full bg-amber" />
                        ) : null}
                      </Link>
                    ))}
                  </div>
                </div>

                <div className="rounded-2xl bg-teal/[0.07] p-4">
                  <div className="flex items-center gap-2 text-teal">
                    <SeatIcon className="h-4 w-4" />
                    <p className="text-xs font-semibold">Kursi ditahan 15 menit</p>
                  </div>
                  <p className="mt-1.5 text-[11px] leading-relaxed text-muted">
                    Setelah kamu memilih kursi, kursi itu terkunci untukmu selama proses
                    pembayaran.
                  </p>
                </div>
              </div>
            </aside>

            <div>
              <div className="flex flex-wrap items-center justify-between gap-3">
                <p className="text-sm text-muted">
                  <span className="font-semibold text-ink">{schedules.length}</span> jadwal
                  ditemukan
                  {travelClass ? ` · ${classLabel(travelClass)}` : ""}
                </p>
                <div className="flex gap-2 overflow-x-auto lg:hidden">
                  {[
                    { value: "", label: "Semua" },
                    { value: "executive", label: "Eksekutif" },
                    { value: "business", label: "Bisnis" },
                    { value: "economy", label: "Ekonomi" },
                  ].map((option) => (
                    <Link
                      key={option.value || "all"}
                      href={hrefWith({ class: option.value })}
                      className={`chip whitespace-nowrap ${travelClass === option.value ? "chip-active" : ""}`}
                    >
                      {option.label}
                    </Link>
                  ))}
                </div>
              </div>

              <div className="mt-2 flex items-center gap-2 overflow-x-auto pb-1 lg:hidden">
                <span className="flex-none font-mono text-[9px] uppercase tracking-[0.14em] text-muted">
                  Urutkan
                </span>
                {[
                  { value: "departure", label: "Keberangkatan" },
                  { value: "price", label: "Harga" },
                  { value: "duration", label: "Tersingkat" },
                ].map((option) => (
                  <Link
                    key={option.value}
                    href={hrefWith({ sort: option.value })}
                    className={`whitespace-nowrap rounded-full px-2.5 py-1 text-[10px] font-semibold transition ${
                      sort === option.value ? "bg-teal/10 text-teal" : "text-muted hover:text-ink"
                    }`}
                  >
                    {option.label}
                  </Link>
                ))}
              </div>

              {errorMessage ? (
                <div className="mt-5">
                  <ErrorState message={errorMessage} actionHref={hrefWith({})} />
                </div>
              ) : schedules.length === 0 ? (
                <div className="mt-5">
                  <EmptyState
                    title="Belum ada jadwal untuk tanggal ini"
                    description="Coba tanggal lain, tukar arah perjalanan, atau longgarkan filter kelas. Jadwal baru ditambahkan setiap hari."
                    icon={<TrainIcon className="h-6 w-6" />}
                    action={
                      <div className="flex flex-wrap justify-center gap-2">
                        <Link href={hrefWith({ date: addDaysToInput(date, 1) })} className="btn-primary">
                          Cek besok
                        </Link>
                        <Link
                          href={hrefWith({
                            origin: destination,
                            destination: origin,
                          })}
                          className="btn-outline"
                        >
                          Tukar arah
                        </Link>
                      </div>
                    }
                  />
                </div>
              ) : (
                <div className="mt-5 space-y-4">
                  {schedules.map((schedule) => (
                    <ScheduleCard key={schedule.id} schedule={schedule} />
                  ))}
                </div>
              )}

              <div className="mt-8 flex items-start gap-3 rounded-2xl border border-line bg-paper/70 p-4 text-xs leading-relaxed text-muted">
                <InfoIcon className="mt-0.5 h-4 w-4 flex-none text-teal" />
                <p>
                  Harga yang ditampilkan adalah harga per penumpang. Sisa kursi dihitung
                  real-time dari inventaris per jadwal — kursi yang sedang ditahan penumpang
                  lain tidak dihitung tersedia.
                </p>
              </div>
            </div>
          </div>
        </section>
      )}
    </>
  );
}

function ScheduleCard({ schedule }: { schedule: Schedule }) {
  const nearlyFull = schedule.available_seats <= 10;

  return (
    <article className="card group overflow-hidden transition-shadow hover:shadow-[0_28px_55px_-38px_rgba(17,28,23,0.55)]">
      <div className="grid gap-5 p-5 sm:grid-cols-[1fr_auto] sm:p-6">
        <div>
          <div className="flex flex-wrap items-center gap-2.5">
            <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-cream text-teal transition-colors group-hover:bg-teal group-hover:text-cream">
              <TrainIcon className="h-[18px] w-[18px]" />
            </span>
            <div>
              <p className="text-sm font-semibold leading-tight">{schedule.train.name}</p>
              <p className="font-mono text-[10px] uppercase tracking-[0.12em] text-muted">
                {schedule.train.code} · {classLabel(schedule.train.class)}
              </p>
            </div>
            <ClassBadge value={schedule.train.class} />
            {nearlyFull ? (
              <span className="rounded-full bg-amber/15 px-2.5 py-1 text-[10px] font-semibold text-amber-deep">
                Sisa {schedule.available_seats} kursi
              </span>
            ) : null}
          </div>

          <div className="mt-5 flex items-end gap-3 sm:gap-5">
            <div className="min-w-[74px]">
              <p className="font-display text-[34px] leading-none">
                {formatTime(schedule.departure_at)}
              </p>
              <p className="mt-1.5 text-[11px] font-medium text-ink-soft">
                {schedule.origin.name}
              </p>
              <p className="font-mono text-[10px] uppercase tracking-[0.1em] text-muted">
                {schedule.origin.code}
              </p>
            </div>

            <div className="flex flex-1 flex-col items-center gap-1.5 pb-1">
              <span className="font-mono text-[10px] text-muted">
                {formatDurationShort(schedule.duration_minutes)}
              </span>
              <div className="flex w-full items-center gap-1.5">
                <span className="h-1.5 w-1.5 rounded-full border border-ink/40" />
                <span className="h-px flex-1 border-t border-dashed border-ink/25" />
                <TrainIcon className="h-3.5 w-3.5 text-teal/70" />
                <span className="h-px flex-1 border-t border-dashed border-ink/25" />
                <span className="h-1.5 w-1.5 rounded-full border border-ink/40" />
              </div>
              <span className="text-[10px] text-muted">langsung</span>
            </div>

            <div className="min-w-[74px] text-right">
              <p className="font-display text-[34px] leading-none">
                {formatTime(schedule.arrival_at)}
              </p>
              <p className="mt-1.5 text-[11px] font-medium text-ink-soft">
                {schedule.destination.name}
              </p>
              <p className="font-mono text-[10px] uppercase tracking-[0.1em] text-muted">
                {schedule.destination.code}
              </p>
            </div>
          </div>

          <div className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] text-muted">
            <span className="inline-flex items-center gap-1.5">
              <SeatIcon className="h-3.5 w-3.5" /> {schedule.available_seats} dari{" "}
              {schedule.total_seats} kursi tersedia
            </span>
            <span className="inline-flex items-center gap-1.5">
              <ClockIcon className="h-3.5 w-3.5" /> {formatDurationShort(schedule.duration_minutes)}{" "}
              perjalanan
            </span>
          </div>
        </div>

        <div className="flex flex-row items-end justify-between gap-4 border-t border-line pt-4 sm:w-[190px] sm:flex-col sm:items-end sm:justify-between sm:border-l sm:border-t-0 sm:pl-6 sm:pt-0">
          <div className="text-left sm:text-right">
            <p className="text-[10px] uppercase tracking-[0.12em] text-muted">Mulai dari</p>
            <p className="text-[22px] font-semibold leading-tight">
              {formatRupiah(schedule.price)}
            </p>
            <p className="text-[10px] text-muted">per penumpang</p>
          </div>
          <Link
            href={`/schedules/${schedule.id}`}
            className="btn-primary gap-1.5 px-4 py-2.5 text-[13px]"
          >
            Pilih kursi <ArrowRightIcon className="h-3.5 w-3.5" />
          </Link>
        </div>
      </div>
    </article>
  );
}
