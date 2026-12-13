import type { Metadata } from "next";

import { PaymentClient } from "@/components/payment-client";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Pembayaran pesanan",
  description: "Selesaikan pembayaran tiket kereta dan terima e-tiket QR secara instan.",
  robots: { index: false, follow: false },
};

export default async function PaymentPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <PaymentClient bookingId={id} />;
}
