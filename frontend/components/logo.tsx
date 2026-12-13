import Link from "next/link";

export function BrandMark({ className = "h-8 w-8" }: { className?: string }) {
  return (
    <svg className={className} viewBox="0 0 40 40" fill="none" aria-hidden="true">
      <rect width="40" height="40" rx="13" fill="var(--color-ink)" />
      <path
        d="M14.5 8.5v23M25.5 8.5v23"
        stroke="var(--color-amber)"
        strokeWidth="2.6"
        strokeLinecap="round"
      />
      <path
        d="M10.5 14.5h19M10.5 21h19M10.5 27.5h19"
        stroke="var(--color-cream)"
        strokeWidth="1.6"
        strokeLinecap="round"
        opacity="0.55"
      />
      <circle cx="20" cy="21" r="2.2" fill="var(--color-cream)" />
    </svg>
  );
}

export function Logo({
  light = false,
  className = "",
}: {
  light?: boolean;
  className?: string;
}) {
  return (
    <Link
      href="/"
      className={`group inline-flex items-center gap-2.5 ${className}`}
      aria-label="Jalur — beranda"
    >
      <BrandMark className="h-9 w-9 transition-transform duration-300 group-hover:-rotate-6" />
      <span className="flex flex-col leading-none">
        <span
          className={`font-display text-[26px] tracking-tight ${light ? "text-cream" : "text-ink"}`}
        >
          jalur
        </span>
        <span
          className={`text-[8px] font-semibold uppercase tracking-[0.32em] ${
            light ? "text-cream/50" : "text-muted"
          }`}
        >
          rail booking
        </span>
      </span>
    </Link>
  );
}
