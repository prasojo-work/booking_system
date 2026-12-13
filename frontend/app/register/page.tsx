import type { Metadata } from "next";

import { AuthForm } from "@/components/auth-form";
import { AuthShell } from "@/components/auth-shell";
import { safeNext } from "@/lib/next-path";

export const metadata: Metadata = {
  title: "Daftar",
  description: "Buat akun Jalur gratis untuk memesan tiket kereta dan mengunci kursi.",
};

export default async function RegisterPage({
  searchParams,
}: {
  searchParams: Promise<{ next?: string | string[] }>;
}) {
  const params = await searchParams;
  const next = safeNext(params.next);
  return (
    <AuthShell mode="register">
      <AuthForm mode="register" next={next} />
    </AuthShell>
  );
}
