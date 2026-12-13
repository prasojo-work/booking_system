import type { Metadata, Viewport } from "next";
import { Instrument_Serif, JetBrains_Mono, Plus_Jakarta_Sans } from "next/font/google";

import { AuthProvider } from "@/components/auth-provider";
import { SiteFooter } from "@/components/site-footer";
import { SiteNav } from "@/components/site-nav";
import "./globals.css";

const jakarta = Plus_Jakarta_Sans({
  subsets: ["latin"],
  variable: "--font-jakarta",
  display: "swap",
});

const instrument = Instrument_Serif({
  subsets: ["latin"],
  weight: "400",
  variable: "--font-instrument",
  display: "swap",
});

const jetbrains = JetBrains_Mono({
  subsets: ["latin"],
  variable: "--font-jetbrains",
  display: "swap",
});

const siteUrl = process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000";

export const metadata: Metadata = {
  metadataBase: new URL(siteUrl),
  title: {
    default: "Jalur — Pesan tiket kereta tanpa drama",
    template: "%s · Jalur",
  },
  description:
    "Cari jadwal, pilih kursi, dan pesan tiket kereta api dalam satu alur. Kursi ditahan 15 menit, tanpa double booking.",
  keywords: ["tiket kereta", "booking kereta", "jadwal kereta", "reservasi kereta api"],
  openGraph: {
    title: "Jalur — Pesan tiket kereta tanpa drama",
    description:
      "Seat-level booking dengan kunci kursi sungguhan. Pilih kursi, tahan 15 menit, bayar, tiket QR langsung terbit.",
    type: "website",
    locale: "id_ID",
  },
  robots: { index: true, follow: true },
};

export const viewport: Viewport = {
  themeColor: "#f7f2e7",
  width: "device-width",
  initialScale: 1,
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="id" className={`${jakarta.variable} ${instrument.variable} ${jetbrains.variable}`}>
      <body className="flex min-h-screen flex-col">
        <AuthProvider>
          <SiteNav />
          <main className="flex-1">{children}</main>
          <SiteFooter />
        </AuthProvider>
      </body>
    </html>
  );
}
