import Link from "next/link";
import type { ReactNode } from "react";

import { CheckCircleIcon, ShieldIcon, TicketIcon, TrainIcon } from "./icons";
import { BrandMark } from "./logo";

export function AuthShell({
  mode,
  children,
}: {
  mode: "login" | "register";
  children: ReactNode;
}) {
  return (
    <div className="container-page py-10 lg:py-14">
      <div className="mx-auto grid max-w-5xl overflow-hidden rounded-[2.5rem] border border-line bg-paper shadow-[0_40px_80px_-60px_rgba(17,28,23,0.6)] lg:grid-cols-[0.92fr_1.08fr]">
        <aside className="relative hidden flex-col justify-between overflow-hidden bg-ink p-9 text-cream lg:flex">
          <div className="pointer-events-none absolute inset-0 rail-grid opacity-[0.08]" />
          <div className="pointer-events-none absolute -right-20 -top-24 h-64 w-64 rounded-full bg-teal/30 blur-3xl" />
          <div className="pointer-events-none absolute -bottom-24 -left-16 h-64 w-64 rounded-full bg-amber/15 blur-3xl" />

          <div className="relative">
            <Link href="/" className="inline-flex items-center gap-2.5">
              <BrandMark className="h-9 w-9" />
              <span className="flex flex-col leading-none">
                <span className="font-display text-2xl">jalur</span>
                <span className="text-[8px] font-semibold uppercase tracking-[0.3em] text-cream/40">
                  rail booking
                </span>
              </span>
            </Link>

            <h2 className="mt-12 font-display text-[2.5rem] leading-[1.02]">
              {mode === "login" ? (
                <>
                  Perjalananmu,
                  <br />
                  <span className="italic text-amber">tersimpan rapi.</span>
                </>
              ) : (
                <>
                  Mulai dari
                  <br />
                  <span className="italic text-amber">satu kursi.</span>
                </>
              )}
            </h2>
            <p className="mt-4 max-w-xs text-xs leading-relaxed text-cream/55">
              Akun Jalur menyimpan e-tiket, riwayat perjalanan, dan status refund — bukan cuma
              menampilkan harga.
            </p>

            <ul className="mt-8 space-y-3">
              {[
                "Kursi ditahan 15 menit saat kamu memesan",
                "E-tiket QR terbit otomatis setelah bayar",
                "Refund diproses tanpa perlu menghubungi admin",
              ].map((item) => (
                <li key={item} className="flex items-start gap-2.5 text-[11px] text-cream/70">
                  <CheckCircleIcon className="mt-0.5 h-4 w-4 flex-none text-amber" />
                  {item}
                </li>
              ))}
            </ul>
          </div>

          <div className="relative mt-10 rounded-2xl border border-cream/10 bg-cream/[0.05] p-4 backdrop-blur-sm">
            <div className="flex items-center justify-between font-mono text-[9px] uppercase tracking-[0.16em] text-cream/40">
              <span className="inline-flex items-center gap-1.5">
                <TrainIcon className="h-3.5 w-3.5 text-amber" /> Argo Parahyangan
              </span>
              <span>Boarding pass</span>
            </div>
            <div className="mt-3 flex items-end justify-between">
              <div>
                <p className="font-display text-3xl leading-none">GMR</p>
                <p className="mt-1 text-[9px] text-cream/45">Gambir</p>
              </div>
              <div className="mx-3 flex flex-1 items-center gap-1.5 pb-2">
                <span className="h-px flex-1 border-t border-dashed border-cream/20" />
                <span className="h-1 w-1 rounded-full bg-amber" />
                <span className="h-px flex-1 border-t border-dashed border-cream/20" />
              </div>
              <div className="text-right">
                <p className="font-display text-3xl leading-none">BDG</p>
                <p className="mt-1 text-[9px] text-cream/45">Bandung</p>
              </div>
            </div>
            <div className="mt-3 flex items-center justify-between border-t border-cream/10 pt-2 text-[9px] text-cream/40">
              <span className="inline-flex items-center gap-1.5">
                <TicketIcon className="h-3 w-3" /> Kursi 1A · EKS-1
              </span>
              <span className="inline-flex items-center gap-1.5">
                <ShieldIcon className="h-3 w-3" /> Protected seat
              </span>
            </div>
          </div>
        </aside>

        <div className="p-7 sm:p-10 lg:p-11">{children}</div>
      </div>
    </div>
  );
}
