import type { Metadata } from "next";

import { OrdersClient } from "@/components/orders-client";

export const metadata: Metadata = {
  title: "Pesanan saya",
  description: "Riwayat pesanan tiket kereta, status pembayaran, dan e-tiket.",
  robots: { index: false, follow: false },
};

export default function OrdersPage() {
  return <OrdersClient />;
}
