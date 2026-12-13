import type {
  AuthResult,
  Booking,
  PaymentDTO,
  Schedule,
  SeatMap,
  Station,
  Ticket,
} from "./types";

export const API_URL = (
  process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080/api/v1"
).replace(/\/$/, "");

// Server components (SSR/ISR) may run in a different network namespace than the
// browser. In Docker Compose the API is reachable as http://api:8080, while the
// browser still needs http://localhost:8080. Keep both concerns separate.
export function serverApiUrl(): string {
  return (process.env.API_URL_INTERNAL ?? API_URL).replace(/\/$/, "");
}

function resolveBaseUrl(): string {
  return typeof window === "undefined" ? serverApiUrl() : API_URL;
}

export class ApiError extends Error {
  status: number;
  code: string;
  details?: unknown;

  constructor(status: number, code: string, message: string, details?: unknown) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

type Envelope<T> = {
  data?: T;
  error?: { code: string; message: string; details?: unknown };
};

type RequestOptions = {
  method?: "GET" | "POST" | "PATCH" | "DELETE";
  body?: unknown;
  token?: string | null;
  signal?: AbortSignal;
  cache?: RequestCache;
};

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const { method = "GET", body, token, signal, cache = "no-store" } = options;

  let res: Response;
  try {
    res = await fetch(`${resolveBaseUrl()}${path}`, {
      method,
      headers: {
        Accept: "application/json",
        ...(body ? { "Content-Type": "application/json" } : {}),
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      body: body ? JSON.stringify(body) : undefined,
      signal,
      cache,
    });
  } catch (error) {
    throw new ApiError(
      0,
      "NETWORK_ERROR",
      "Tidak bisa terhubung ke server Jalur. Pastikan API sedang berjalan.",
      error,
    );
  }

  let payload: Envelope<T> | null = null;
  const text = await res.text();
  if (text) {
    try {
      payload = JSON.parse(text) as Envelope<T>;
    } catch {
      payload = null;
    }
  }

  if (!res.ok) {
    const err = payload?.error;
    throw new ApiError(
      res.status,
      err?.code ?? "REQUEST_FAILED",
      err?.message ?? "Permintaan gagal diproses.",
      err?.details,
    );
  }

  return payload?.data as T;
}

async function requestList<T>(
  path: string,
  options: RequestOptions = {},
): Promise<{ data: T[]; meta: Record<string, unknown> }> {
  let res: Response;
  try {
    res = await fetch(`${resolveBaseUrl()}${path}`, {
      method: options.method ?? "GET",
      headers: {
        Accept: "application/json",
        ...(options.body ? { "Content-Type": "application/json" } : {}),
        ...(options.token ? { Authorization: `Bearer ${options.token}` } : {}),
      },
      body: options.body ? JSON.stringify(options.body) : undefined,
      signal: options.signal,
      cache: options.cache ?? "no-store",
    });
  } catch (error) {
    throw new ApiError(
      0,
      "NETWORK_ERROR",
      "Tidak bisa terhubung ke server Jalur. Pastikan API sedang berjalan.",
      error,
    );
  }

  let payload: (Envelope<T[]> & { meta?: Record<string, unknown> }) | null = null;
  const text = await res.text();
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = null;
    }
  }
  if (!res.ok) {
    const err = payload?.error;
    throw new ApiError(
      res.status,
      err?.code ?? "REQUEST_FAILED",
      err?.message ?? "Permintaan gagal diproses.",
      err?.details,
    );
  }
  return { data: (payload?.data ?? []) as T[], meta: payload?.meta ?? {} };
}

export const api = {
  stations: () => request<Station[]>("/stations"),

  searchSchedules: (params: {
    origin: string;
    destination: string;
    date?: string;
    class?: string;
    sort?: string;
  }) => {
    const query = new URLSearchParams();
    query.set("origin", params.origin);
    query.set("destination", params.destination);
    if (params.date) query.set("date", params.date);
    if (params.class) query.set("class", params.class);
    if (params.sort) query.set("sort", params.sort);
    return requestList<Schedule>(`/schedules?${query.toString()}`);
  },

  schedule: (id: string) => request<Schedule>(`/schedules/${id}`),

  seatMap: (scheduleId: string) => request<SeatMap>(`/schedules/${scheduleId}/seats`),

  register: (body: { name: string; email: string; password: string }) =>
    request<AuthResult>("/auth/register", { method: "POST", body }),

  login: (body: { email: string; password: string }) =>
    request<AuthResult>("/auth/login", { method: "POST", body }),

  me: (token: string) => request<{ user: AuthResult["user"] }>("/auth/me", { token }),

  createBooking: (
    token: string,
    body: { schedule_id: string; seat_id: string; passenger: { name: string; id_number: string } },
  ) => request<Booking>("/bookings", { method: "POST", body, token }),

  bookings: (token: string) => requestList<Booking>("/bookings", { token }),

  booking: (token: string, id: string) => request<Booking>(`/bookings/${id}`, { token }),

  cancelBooking: (token: string, id: string) =>
    request<Booking>(`/bookings/${id}/cancel`, { method: "POST", token }),

  payBooking: (token: string, id: string) =>
    request<PaymentDTO>(`/bookings/${id}/pay`, { method: "POST", token }),

  mockPay: (token: string, id: string) =>
    request<{ paid: boolean }>(`/bookings/${id}/mock-pay`, { method: "POST", token }),

  ticket: (code: string) => request<Ticket>(`/tickets/${encodeURIComponent(code)}`),
};
