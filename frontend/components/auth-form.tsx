"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { useAuth } from "./auth-provider";
import { AlertIcon, ArrowRightIcon, EyeIcon, EyeOffIcon } from "./icons";
import { Spinner } from "./ui";
import { api, ApiError } from "@/lib/api";

type Mode = "login" | "register";

export function AuthForm({ mode, next }: { mode: Mode; next: string }) {
  const router = useRouter();
  const { signIn } = useAuth();

  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [loading, setLoading] = useState(false);

  const isLogin = mode === "login";

  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);

    const errors: Record<string, string> = {};
    if (!isLogin && name.trim().length < 2) errors.name = "Nama minimal 2 karakter.";
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) {
      errors.email = "Masukkan alamat email yang valid.";
    }
    if (password.length < 8) errors.password = "Kata sandi minimal 8 karakter.";
    setFieldErrors(errors);
    if (Object.keys(errors).length > 0) return;

    setLoading(true);
    try {
      const result = isLogin
        ? await api.login({ email: email.trim(), password })
        : await api.register({ name: name.trim(), email: email.trim(), password });
      signIn(result);
      router.replace(next);
      router.refresh();
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.message
          : "Terjadi kesalahan. Coba lagi sebentar lagi.",
      );
    } finally {
      setLoading(false);
    }
  }

  function fillDemo() {
    setEmail("demo@jalur.id");
    setPassword("demo1234");
    setFieldErrors({});
    setError(null);
  }

  return (
    <div>
      <span className="eyebrow">{isLogin ? "Selamat datang kembali" : "Mulai perjalananmu"}</span>
      <h1 className="mt-3 font-display text-[clamp(2rem,3.5vw,2.8rem)] leading-none">
        {isLogin ? "Masuk ke akun Jalur" : "Buat akun Jalur"}
      </h1>
      <p className="mt-3 text-sm leading-relaxed text-muted">
        {isLogin
          ? "Lanjutkan pesanan, cek e-tiket, dan kelola refund dalam satu tempat."
          : "Gratis, kurang dari satu menit. Kamu butuh akun untuk menahan kursi dan membeli tiket."}
      </p>

      <form onSubmit={submit} className="mt-7 space-y-4" noValidate>
        {!isLogin ? (
          <div>
            <label htmlFor="auth-name" className="label">
              Nama lengkap
            </label>
            <input
              id="auth-name"
              className="input"
              value={name}
              onChange={(event) => setName(event.target.value)}
              placeholder="Sesuai KTP atau paspor"
              autoComplete="name"
              maxLength={80}
            />
            {fieldErrors.name ? (
              <p className="mt-1 text-[11px] text-clay">{fieldErrors.name}</p>
            ) : null}
          </div>
        ) : null}

        <div>
          <label htmlFor="auth-email" className="label">
            Email
          </label>
          <input
            id="auth-email"
            type="email"
            className="input"
            value={email}
            onChange={(event) => setEmail(event.target.value)}
            placeholder="nama@email.com"
            autoComplete="email"
            inputMode="email"
          />
          {fieldErrors.email ? (
            <p className="mt-1 text-[11px] text-clay">{fieldErrors.email}</p>
          ) : null}
        </div>

        <div>
          <label htmlFor="auth-password" className="label">
            Kata sandi
          </label>
          <div className="relative">
            <input
              id="auth-password"
              type={showPassword ? "text" : "password"}
              className="input pr-12"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              placeholder={isLogin ? "Kata sandi akunmu" : "Minimal 8 karakter"}
              autoComplete={isLogin ? "current-password" : "new-password"}
            />
            <button
              type="button"
              onClick={() => setShowPassword((value) => !value)}
              className="absolute right-2 top-1/2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-lg text-muted transition hover:bg-ink/[0.05] hover:text-ink"
              aria-label={showPassword ? "Sembunyikan kata sandi" : "Tampilkan kata sandi"}
            >
              {showPassword ? <EyeOffIcon className="h-4 w-4" /> : <EyeIcon className="h-4 w-4" />}
            </button>
          </div>
          {fieldErrors.password ? (
            <p className="mt-1 text-[11px] text-clay">{fieldErrors.password}</p>
          ) : !isLogin ? (
            <p className="mt-1 text-[11px] text-muted">
              Gunakan minimal 8 karakter, kombinasi huruf dan angka.
            </p>
          ) : null}
        </div>

        {error ? (
          <div className="flex items-start gap-2 rounded-xl border border-clay/20 bg-clay/[0.06] px-3 py-2.5 text-[11px] leading-relaxed text-clay">
            <AlertIcon className="mt-0.5 h-3.5 w-3.5 flex-none" />
            {error}
          </div>
        ) : null}

        <button type="submit" disabled={loading} className="btn-primary w-full gap-2 py-3.5">
          {loading ? (
            <>
              <Spinner className="h-4 w-4" />
              {isLogin ? "Masuk…" : "Mendaftar…"}
            </>
          ) : (
            <>
              {isLogin ? "Masuk" : "Daftar sekarang"}
              <ArrowRightIcon className="h-4 w-4" />
            </>
          )}
        </button>
      </form>

      {isLogin ? (
        <div className="mt-4 flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-dashed border-line bg-cream/60 px-4 py-3">
          <div>
            <p className="text-[11px] font-semibold">Coba akun demo</p>
            <p className="font-mono text-[10px] text-muted">demo@jalur.id · demo1234</p>
          </div>
          <button
            type="button"
            onClick={fillDemo}
            className="text-[11px] font-semibold text-teal underline-offset-2 hover:underline"
          >
            Isi otomatis
          </button>
        </div>
      ) : null}

      <p className="mt-6 text-center text-xs text-muted">
        {isLogin ? "Belum punya akun? " : "Sudah punya akun? "}
        <Link
          href={`${isLogin ? "/register" : "/login"}?next=${encodeURIComponent(next)}`}
          className="font-semibold text-ink underline-offset-2 hover:text-teal hover:underline"
        >
          {isLogin ? "Daftar gratis" : "Masuk di sini"}
        </Link>
      </p>

      {!isLogin ? (
        <p className="mt-5 text-center text-[10px] leading-relaxed text-muted/80">
          Dengan mendaftar, kamu menyetujui syarat layanan dan kebijakan privasi demo ini.
          Proyek portofolio — hindari menggunakan data pribadi sungguhan.
        </p>
      ) : null}
    </div>
  );
}
