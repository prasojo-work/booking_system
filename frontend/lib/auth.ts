"use client";

import type { AuthResult, User } from "./types";

const TOKEN_KEY = "jalur.auth.token";
const USER_KEY = "jalur.auth.user";

export type StoredAuth = {
  token: string;
  user: User;
};

export function loadAuth(): StoredAuth | null {
  if (typeof window === "undefined") return null;
  const token = window.localStorage.getItem(TOKEN_KEY);
  const rawUser = window.localStorage.getItem(USER_KEY);
  if (!token || !rawUser) return null;
  try {
    return { token, user: JSON.parse(rawUser) as User };
  } catch {
    return null;
  }
}

export function saveAuth(result: AuthResult): void {
  if (typeof window === "undefined") return;
  window.localStorage.setItem(TOKEN_KEY, result.token);
  window.localStorage.setItem(USER_KEY, JSON.stringify(result.user));
}

export function clearAuth(): void {
  if (typeof window === "undefined") return;
  window.localStorage.removeItem(TOKEN_KEY);
  window.localStorage.removeItem(USER_KEY);
}

export function getToken(): string | null {
  if (typeof window === "undefined") return null;
  return window.localStorage.getItem(TOKEN_KEY);
}

export function authQuery(nextPath: string): string {
  return `?next=${encodeURIComponent(nextPath)}`;
}
