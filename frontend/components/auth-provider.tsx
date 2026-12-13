"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";

import { clearAuth, loadAuth, saveAuth } from "@/lib/auth";
import type { AuthResult, User } from "@/lib/types";

type AuthContextValue = {
  user: User | null;
  token: string | null;
  ready: boolean;
  signIn: (result: AuthResult) => void;
  signOut: () => void;
  setUser: (user: User) => void;
};

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUserState] = useState<User | null>(null);
  const [token, setToken] = useState<string | null>(null);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    const stored = loadAuth();
    if (stored) {
      setUserState(stored.user);
      setToken(stored.token);
    }
    setReady(true);
  }, []);

  const signIn = useCallback((result: AuthResult) => {
    saveAuth(result);
    setUserState(result.user);
    setToken(result.token);
  }, []);

  const signOut = useCallback(() => {
    clearAuth();
    setUserState(null);
    setToken(null);
  }, []);

  const setUser = useCallback((next: User) => {
    setUserState(next);
    const stored = loadAuth();
    if (stored) {
      saveAuth({ token: stored.token, user: next });
    }
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({ user, token, ready, signIn, signOut, setUser }),
    [user, token, ready, signIn, signOut, setUser],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error("useAuth must be used inside <AuthProvider>");
  }
  return ctx;
}
