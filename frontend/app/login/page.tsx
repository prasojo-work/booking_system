import type { Metadata } from "next";

import { AuthForm } from "@/components/auth-form";
import { AuthShell } from "@/components/auth-shell";
import { safeNext } from "@/lib/next-path";

export const metadata: Metadata = {
  title: "Masuk",
  description: "Masuk ke akun Jalur untuk melanjutkan pesanan dan melihat e-tiket.",
};

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ next?: string | string[] }>;
}) {
  const params = await searchParams;
  const next = safeNext(params.next);
  return (
    <AuthShell mode="login">
      <AuthForm mode="login" next={next} />
    </AuthShell>
  );
}
