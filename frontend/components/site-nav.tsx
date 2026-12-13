"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";

import { useAuth } from "./auth-provider";
import { ChevronDownIcon, CloseIcon, LogOutIcon, MenuIcon, TicketIcon } from "./icons";
import { Logo } from "./logo";

const links = [
  { href: "/search", label: "Cari tiket" },
  { href: "/#rute", label: "Rute" },
  { href: "/engineering", label: "Cara kerja" },
];

export function SiteNav() {
  const pathname = usePathname();
  const router = useRouter();
  const { user, ready, signOut } = useAuth();
  const [mobileOpen, setMobileOpen] = useState(false);
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    setMobileOpen(false);
    setMenuOpen(false);
  }, [pathname]);

  useEffect(() => {
    if (!menuOpen) return;
    const onPointerDown = (event: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) {
        setMenuOpen(false);
      }
    };
    document.addEventListener("mousedown", onPointerDown);
    return () => document.removeEventListener("mousedown", onPointerDown);
  }, [menuOpen]);

  const isSearchPage = pathname.startsWith("/search") || pathname.startsWith("/schedules");

  return (
    <header className="no-print sticky top-0 z-50 border-b border-ink/[0.06] bg-cream/85 backdrop-blur-xl">
      <div className="container-page flex h-[72px] items-center justify-between gap-6">
        <Logo />

        <nav className="hidden items-center gap-1 md:flex" aria-label="Navigasi utama">
          {links.map((link) => {
            const active =
              link.href === "/search"
                ? isSearchPage
                : link.href === "/engineering"
                  ? pathname.startsWith("/engineering")
                  : false;
            return (
              <Link
                key={link.href}
                href={link.href}
                className={`rounded-full px-4 py-2 text-sm font-medium transition-colors ${
                  active ? "bg-ink/[0.055] text-ink" : "text-ink/65 hover:bg-ink/[0.04] hover:text-ink"
                }`}
              >
                {link.label}
              </Link>
            );
          })}
        </nav>

        <div className="hidden items-center gap-2 md:flex">
          {!ready ? (
            <div className="skeleton h-10 w-28 rounded-full" />
          ) : user ? (
            <>
              <Link href="/orders" className="btn-ghost">
                <TicketIcon className="h-4 w-4" />
                Pesanan
              </Link>
              <div className="relative" ref={menuRef}>
                <button
                  type="button"
                  onClick={() => setMenuOpen((open) => !open)}
                  className="flex items-center gap-2 rounded-full border border-line bg-paper py-1.5 pl-1.5 pr-3 text-sm font-semibold transition hover:border-ink/25"
                  aria-expanded={menuOpen}
                  aria-haspopup="menu"
                >
                  <span className="flex h-8 w-8 items-center justify-center rounded-full bg-pine text-xs font-bold text-cream">
                    {user.name.slice(0, 1).toUpperCase()}
                  </span>
                  <span className="max-w-[110px] truncate">{user.name.split(" ")[0]}</span>
                  <ChevronDownIcon
                    className={`h-3.5 w-3.5 text-muted transition-transform ${menuOpen ? "rotate-180" : ""}`}
                  />
                </button>
                {menuOpen ? (
                  <div
                    role="menu"
                    className="absolute right-0 top-[calc(100%+10px)] w-60 overflow-hidden rounded-2xl border border-line bg-paper p-2 shadow-[0_30px_60px_-30px_rgba(17,28,23,0.45)]"
                  >
                    <div className="px-3 py-2.5">
                      <p className="truncate text-sm font-semibold">{user.name}</p>
                      <p className="truncate text-xs text-muted">{user.email}</p>
                    </div>
                    <div className="my-1 h-px bg-line" />
                    <Link
                      href="/orders"
                      className="flex items-center gap-2 rounded-xl px-3 py-2.5 text-sm text-ink-soft hover:bg-ink/[0.05]"
                      role="menuitem"
                    >
                      <TicketIcon className="h-4 w-4" />
                      Pesanan saya
                    </Link>
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        signOut();
                        setMenuOpen(false);
                        router.push("/");
                      }}
                      className="flex w-full items-center gap-2 rounded-xl px-3 py-2.5 text-left text-sm text-clay hover:bg-clay/[0.06]"
                    >
                      <LogOutIcon className="h-4 w-4" />
                      Keluar
                    </button>
                  </div>
                ) : null}
              </div>
            </>
          ) : (
            <>
              <Link href="/login" className="btn-ghost">
                Masuk
              </Link>
              <Link href="/register" className="btn-primary">
                Daftar gratis
              </Link>
            </>
          )}
        </div>

        <button
          type="button"
          className="inline-flex h-11 w-11 items-center justify-center rounded-full border border-line bg-paper text-ink md:hidden"
          onClick={() => setMobileOpen((open) => !open)}
          aria-label={mobileOpen ? "Tutup menu" : "Buka menu"}
          aria-expanded={mobileOpen}
        >
          {mobileOpen ? <CloseIcon className="h-5 w-5" /> : <MenuIcon className="h-5 w-5" />}
        </button>
      </div>

      {mobileOpen ? (
        <div className="border-t border-line bg-cream md:hidden">
          <div className="container-page space-y-1 py-4">
            {links.map((link) => (
              <Link
                key={link.href}
                href={link.href}
                className="block rounded-xl px-3 py-3 text-sm font-semibold text-ink-soft hover:bg-ink/[0.04]"
              >
                {link.label}
              </Link>
            ))}
            <div className="my-3 h-px bg-line" />
            {ready && user ? (
              <>
                <div className="px-3 py-2">
                  <p className="text-sm font-semibold">{user.name}</p>
                  <p className="text-xs text-muted">{user.email}</p>
                </div>
                <Link
                  href="/orders"
                  className="block rounded-xl px-3 py-3 text-sm font-semibold text-ink-soft hover:bg-ink/[0.04]"
                >
                  Pesanan saya
                </Link>
                <button
                  type="button"
                  onClick={() => {
                    signOut();
                    router.push("/");
                  }}
                  className="block w-full rounded-xl px-3 py-3 text-left text-sm font-semibold text-clay hover:bg-clay/[0.05]"
                >
                  Keluar
                </button>
              </>
            ) : ready ? (
              <div className="flex gap-2 px-1 pt-1">
                <Link href="/login" className="btn-outline flex-1">
                  Masuk
                </Link>
                <Link href="/register" className="btn-primary flex-1">
                  Daftar
                </Link>
              </div>
            ) : null}
          </div>
        </div>
      ) : null}
    </header>
  );
}
