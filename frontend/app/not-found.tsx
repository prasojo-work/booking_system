import Link from "next/link";

import { ArrowRightIcon, TrainIcon } from "@/components/icons";

export default function NotFound() {
  return (
    <div className="relative overflow-hidden py-24">
      <div className="pointer-events-none absolute inset-0 rail-grid opacity-40" />
      <div className="container-page relative text-center">
        <p className="font-display text-[clamp(5rem,14vw,10rem)] leading-none text-ink/10">404</p>

        <div className="mx-auto -mt-10 flex h-16 w-16 items-center justify-center rounded-2xl bg-ink text-cream">
          <TrainIcon className="h-8 w-8" />
        </div>

        <h1 className="mt-6 font-display text-4xl">Kereta ini tidak ada di jalur</h1>
        <p className="mx-auto mt-3 max-w-md text-sm leading-relaxed text-muted">
          Halaman yang kamu cari sudah pindah, dibatalkan, atau tidak pernah ada. Kembali ke
          jadwal yang tersedia, yuk.
        </p>

        <div className="mt-7 flex flex-wrap justify-center gap-2">
          <Link href="/search" className="btn-primary gap-2">
            Cari tiket <ArrowRightIcon className="h-4 w-4" />
          </Link>
          <Link href="/" className="btn-outline">
            Ke beranda
          </Link>
        </div>
      </div>
    </div>
  );
}
