export const JAKARTA_TZ = "Asia/Jakarta";

const rupiah = new Intl.NumberFormat("id-ID", {
  style: "currency",
  currency: "IDR",
  maximumFractionDigits: 0,
});

export function formatRupiah(amount: number): string {
  return rupiah.format(amount).replace(/\u00a0/g, " ");
}

export function formatTime(iso: string): string {
  const parts = new Intl.DateTimeFormat("en-GB", {
    timeZone: JAKARTA_TZ,
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).formatToParts(new Date(iso));
  const hour = parts.find((p) => p.type === "hour")?.value ?? "00";
  const minute = parts.find((p) => p.type === "minute")?.value ?? "00";
  return `${hour}:${minute}`;
}

export function formatDateShort(iso: string): string {
  return new Intl.DateTimeFormat("id-ID", {
    timeZone: JAKARTA_TZ,
    weekday: "short",
    day: "numeric",
    month: "short",
  }).format(new Date(iso));
}

export function formatDateLong(iso: string): string {
  return new Intl.DateTimeFormat("id-ID", {
    timeZone: JAKARTA_TZ,
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
  }).format(new Date(iso));
}

export function formatDateHeading(dateInput: string): string {
  return formatDateLong(`${dateInput}T00:00:00+07:00`);
}

export function formatMonthYear(iso: string): string {
  return new Intl.DateTimeFormat("id-ID", {
    timeZone: JAKARTA_TZ,
    month: "long",
    year: "numeric",
  }).format(new Date(iso));
}

export function formatDuration(minutes: number): string {
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  if (h === 0) return `${m} menit`;
  if (m === 0) return `${h} jam`;
  return `${h} jam ${m} menit`;
}

export function formatDurationShort(minutes: number): string {
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  return m === 0 ? `${h}j` : `${h}j ${m}m`;
}

/** Returns YYYY-MM-DD in Asia/Jakarta. */
export function dateInputInJakarta(date: Date = new Date()): string {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: JAKARTA_TZ,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(date);
}

export function todayJakarta(): string {
  return dateInputInJakarta(new Date());
}

export function tomorrowJakarta(): string {
  const now = new Date();
  return dateInputInJakarta(new Date(now.getTime() + 24 * 60 * 60 * 1000));
}

export function addDaysToInput(dateInput: string, days: number): string {
  const base = new Date(`${dateInput}T12:00:00+07:00`);
  base.setUTCDate(base.getUTCDate() + days);
  return dateInputInJakarta(base);
}

export function isPastDate(dateInput: string): boolean {
  return dateInput < todayJakarta();
}

export function classLabel(value: string): string {
  switch (value) {
    case "executive":
      return "Eksekutif";
    case "business":
      return "Bisnis";
    case "economy":
      return "Ekonomi";
    default:
      return value;
  }
}

export function statusLabel(status: string): string {
  switch (status) {
    case "pending":
      return "Menunggu bayar";
    case "paid":
      return "Lunas";
    case "cancelled":
      return "Dibatalkan";
    case "expired":
      return "Kedaluwarsa";
    case "refunded":
      return "Direfund";
    default:
      return status;
  }
}

export const statusStyles: Record<string, string> = {
  pending: "bg-amber/20 text-amber-deep",
  paid: "bg-teal/12 text-teal",
  cancelled: "bg-clay/10 text-clay",
  expired: "bg-ink/8 text-muted",
  refunded: "bg-teal/12 text-teal",
};

export function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? "")
    .join("");
}

export function pluralize(count: number, singular: string, plural?: string): string {
  return `${count} ${count === 1 ? singular : (plural ?? singular)}`;
}

export function maskId(idNumber: string): string {
  if (idNumber.length <= 6) return idNumber;
  return `${idNumber.slice(0, 4)}••••${idNumber.slice(-4)}`;
}

export function isUpcoming(iso: string): boolean {
  return new Date(iso).getTime() > Date.now();
}
