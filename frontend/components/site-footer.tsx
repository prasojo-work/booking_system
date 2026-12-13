import Link from "next/link";

import { Logo } from "./logo";

const columns = [
  {
    title: "Jelajahi",
    links: [
      { label: "Cari tiket", href: "/search" },
      { label: "Rute populer", href: "/#rute" },
      { label: "Cara kerja", href: "/engineering" },
      { label: "Pesanan saya", href: "/orders" },
    ],
  },
  {
    title: "Bantuan",
    links: [
      { label: "Pusat bantuan", href: "/#faq" },
      { label: "Kebijakan refund", href: "/#faq" },
      { label: "Syarat & ketentuan", href: "/#faq" },
      { label: "Privasi", href: "/#faq" },
    ],
  },
];

export function SiteFooter() {
  return (
    <footer className="no-print relative mt-24 overflow-hidden bg-ink text-cream/70">
      <div className="pointer-events-none absolute -right-24 -top-32 h-80 w-80 rounded-full bg-teal/20 blur-3xl" />
      <div className="container-page relative py-14">
        <div className="grid gap-12 md:grid-cols-[1.6fr_1fr_1fr]">
          <div>
            <Logo light />
            <p className="mt-5 max-w-sm text-sm leading-relaxed text-cream/60">
              Platform pemesanan tiket kereta dengan kunci kursi sungguhan: satu kursi, satu
              penumpang, tanpa double booking.
            </p>
            <div className="mt-6 flex flex-wrap gap-2">
              <span className="rounded-full border border-cream/15 px-3 py-1 text-[11px] text-cream/60">
                Go + Gin
              </span>
              <span className="rounded-full border border-cream/15 px-3 py-1 text-[11px] text-cream/60">
                PostgreSQL
              </span>
              <span className="rounded-full border border-cream/15 px-3 py-1 text-[11px] text-cream/60">
                Redis / Valkey
              </span>
              <span className="rounded-full border border-cream/15 px-3 py-1 text-[11px] text-cream/60">
                Next.js
              </span>
            </div>
          </div>

          {columns.map((column) => (
            <div key={column.title}>
              <h4 className="text-[11px] font-semibold uppercase tracking-[0.2em] text-cream/40">
                {column.title}
              </h4>
              <ul className="mt-4 space-y-2.5">
                {column.links.map((link) => (
                  <li key={link.label}>
                    <Link
                      href={link.href}
                      className="text-sm text-cream/70 transition hover:text-amber"
                    >
                      {link.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>

        <div className="mt-12 flex flex-col gap-3 border-t border-cream/10 pt-6 text-[11px] text-cream/40 sm:flex-row sm:items-center sm:justify-between">
          <p>© {new Date().getFullYear()} Jalur. Proyek portofolio — bukan layanan komersial.</p>
          <p className="font-mono text-[10px] uppercase tracking-[0.18em]">
            Hold 15 menit · Row lock · Idempotent webhook
          </p>
        </div>
      </div>
    </footer>
  );
}
