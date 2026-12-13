import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { cache } from "react";

import { SeatBooking } from "@/components/seat-booking";
import { ErrorState } from "@/components/ui";
import { api, ApiError } from "@/lib/api";
import { formatDateLong, formatTime } from "@/lib/format";
import type { SeatMap } from "@/lib/types";

export const dynamic = "force-dynamic";

const getSeatMap = cache(async (id: string): Promise<SeatMap | null> => {
  try {
    return await api.seatMap(id);
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) return null;
    throw error;
  }
});

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  try {
    const seatMap = await getSeatMap(id);
    if (!seatMap) return { title: "Jadwal tidak ditemukan" };
    const { schedule } = seatMap;
    return {
      title: `Kursi ${schedule.train.name} ${schedule.origin.code} → ${schedule.destination.code}`,
      description: `Pilih kursi ${schedule.train.name} dari ${schedule.origin.name} ke ${schedule.destination.name}, ${formatDateLong(schedule.departure_at)} pukul ${formatTime(schedule.departure_at)}.`,
    };
  } catch {
    return { title: "Pilih kursi" };
  }
}

export default async function SchedulePage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;

  let seatMap: SeatMap | null = null;
  let errorMessage: string | null = null;

  try {
    seatMap = await getSeatMap(id);
  } catch (error) {
    errorMessage =
      error instanceof ApiError
        ? error.message
        : "Tidak bisa memuat denah kursi. Pastikan API sedang berjalan.";
  }

  if (!seatMap && !errorMessage) {
    notFound();
  }

  if (errorMessage) {
    return (
      <div className="container-page py-16">
        <ErrorState
          title="Denah kursi tidak tersedia"
          message={errorMessage}
          actionHref="/search"
          actionLabel="Kembali ke pencarian"
        />
      </div>
    );
  }

  return <SeatBooking initialSeatMap={seatMap as SeatMap} />;
}
