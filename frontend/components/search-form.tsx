"use client";

import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";

import { todayJakarta, tomorrowJakarta } from "@/lib/format";
import type { Station } from "@/lib/types";
import { CalendarIcon, SearchIcon, SwapIcon, UsersIcon } from "./icons";

type SearchFormProps = {
  stations: Station[];
  initial?: {
    origin?: string;
    destination?: string;
    date?: string;
  };
  variant?: "hero" | "compact";
  className?: string;
};

export function SearchForm({ stations, initial, variant = "hero", className = "" }: SearchFormProps) {
  const router = useRouter();
  const codes = useMemo(() => stations.map((s) => s.code), [stations]);
  const defaultOrigin = initial?.origin && codes.includes(initial.origin) ? initial.origin : "GMR";
  const defaultDestination =
    initial?.destination && codes.includes(initial.destination) ? initial.destination : "BDG";

  const [origin, setOrigin] = useState(defaultOrigin);
  const [destination, setDestination] = useState(defaultDestination);
  const [date, setDate] = useState(initial?.date || tomorrowJakarta());
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const today = todayJakarta();

  function swap() {
    setOrigin(destination);
    setDestination(origin);
    setError(null);
  }

  function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!origin || !destination) {
      setError("Pilih stasiun asal dan tujuan terlebih dahulu.");
      return;
    }
    if (origin === destination) {
      setError("Stasiun asal dan tujuan tidak boleh sama.");
      return;
    }
    if (date < today) {
      setError("Tanggal keberangkatan sudah lewat.");
      return;
    }
    setError(null);
    setSubmitting(true);
    const params = new URLSearchParams({ origin, destination, date });
    router.push(`/search?${params.toString()}`);
  }

  const isCompact = variant === "compact";

  return (
    <form
      onSubmit={submit}
      className={`relative rounded-3xl border border-line bg-paper p-3 shadow-[var(--shadow-soft)] ${
        isCompact ? "" : "sm:p-4"
      } ${className}`}
      aria-label="Form pencarian tiket"
    >
      <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-[1.15fr_1.15fr_0.95fr_0.8fr_auto]">
        <div className="rounded-2xl px-3 py-2.5 transition-colors hover:bg-cream/60">
          <label htmlFor="search-origin" className="label">
            Dari
          </label>
          <select
            id="search-origin"
            className="select !border-0 !bg-transparent !px-0 !py-0.5 !text-[15px] font-semibold !ring-0"
            value={origin}
            onChange={(event) => {
              setOrigin(event.target.value);
              setError(null);
            }}
          >
            {stations.map((station) => (
              <option key={station.code} value={station.code}>
                {station.name === station.city ? station.name : `${station.name} · ${station.city}`}
              </option>
            ))}
          </select>
        </div>

        <div className="relative rounded-2xl px-3 py-2.5 transition-colors hover:bg-cream/60">
          <label htmlFor="search-destination" className="label">
            Ke
          </label>
          <select
            id="search-destination"
            className="select !border-0 !bg-transparent !px-0 !py-0.5 !text-[15px] font-semibold !ring-0"
            value={destination}
            onChange={(event) => {
              setDestination(event.target.value);
              setError(null);
            }}
          >
            {stations.map((station) => (
              <option key={station.code} value={station.code}>
                {station.name === station.city ? station.name : `${station.name} · ${station.city}`}
              </option>
            ))}
          </select>
          <button
            type="button"
            onClick={swap}
            aria-label="Tukar stasiun asal dan tujuan"
            className="absolute -left-4 top-1/2 z-10 hidden h-8 w-8 -translate-y-1/2 items-center justify-center rounded-full border border-line bg-paper text-ink-soft shadow-sm transition hover:rotate-180 hover:border-teal hover:text-teal sm:flex"
          >
            <SwapIcon className="h-3.5 w-3.5" />
          </button>
        </div>

        <div className="rounded-2xl px-3 py-2.5 transition-colors hover:bg-cream/60">
          <span className="label flex items-center gap-1.5">
            <CalendarIcon className="h-3 w-3" /> Tanggal
          </span>
          <input
            type="date"
            min={today}
            value={date}
            onChange={(event) => {
              setDate(event.target.value);
              setError(null);
            }}
            className="w-full cursor-pointer border-0 bg-transparent p-0 text-[15px] font-semibold text-ink outline-none [color-scheme:light]"
            aria-label="Tanggal keberangkatan"
          />
        </div>

        <div className="hidden rounded-2xl px-3 py-2.5 transition-colors hover:bg-cream/60 lg:block">
          <span className="label flex items-center gap-1.5">
            <UsersIcon className="h-3 w-3" /> Penumpang
          </span>
          <p className="text-[15px] font-semibold text-ink">1 dewasa</p>
        </div>

        <div className={`flex items-end ${isCompact ? "" : "lg:pb-0"}`}>
          <button
            type="submit"
            disabled={submitting}
            className="btn-amber h-[52px] w-full gap-2 px-6 text-[15px] lg:w-auto"
          >
            <SearchIcon className="h-4 w-4" />
            {submitting ? "Mencari…" : "Cari tiket"}
          </button>
        </div>
      </div>

      {error ? (
        <p className="px-3 pb-1 pt-2 text-xs font-medium text-clay">{error}</p>
      ) : (
        <p className="hidden px-3 pb-0.5 pt-2 text-[11px] text-muted/70 sm:block">
          Satu pesanan untuk satu kursi · kursi ditahan 15 menit setelah dipilih
        </p>
      )}
    </form>
  );
}
