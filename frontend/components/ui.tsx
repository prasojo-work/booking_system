import Link from "next/link";
import type { ReactNode } from "react";

import { classLabel, statusLabel, statusStyles } from "@/lib/format";
import { AlertIcon } from "./icons";

export function StatusBadge({ status }: { status: string }) {
  return (
    <span className={`status-badge ${statusStyles[status] ?? "bg-ink/8 text-muted"}`}>
      <span className="h-1.5 w-1.5 rounded-full bg-current" />
      {statusLabel(status)}
    </span>
  );
}

export function ClassBadge({ value }: { value: string }) {
  return (
    <span className="inline-flex items-center rounded-full border border-line bg-cream/70 px-2.5 py-1 text-[10px] font-semibold uppercase tracking-[0.12em] text-ink-soft">
      {classLabel(value)}
    </span>
  );
}

export function Spinner({ className = "h-5 w-5" }: { className?: string }) {
  return (
    <svg className={`animate-spin ${className}`} viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <circle cx="12" cy="12" r="9" stroke="currentColor" strokeWidth="2.5" opacity="0.2" />
      <path
        d="M21 12a9 9 0 0 0-9-9"
        stroke="currentColor"
        strokeWidth="2.5"
        strokeLinecap="round"
      />
    </svg>
  );
}

export function EmptyState({
  title,
  description,
  icon,
  action,
}: {
  title: string;
  description: string;
  icon?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="card flex flex-col items-center px-6 py-16 text-center">
      <div className="mb-5 flex h-14 w-14 items-center justify-center rounded-2xl bg-sand/70 text-ink-soft">
        {icon ?? <AlertIcon className="h-6 w-6" />}
      </div>
      <h3 className="font-display text-2xl">{title}</h3>
      <p className="mt-2 max-w-md text-sm leading-relaxed text-muted">{description}</p>
      {action ? <div className="mt-6">{action}</div> : null}
    </div>
  );
}

export function ErrorState({
  title = "Ada yang tidak beres",
  message,
  actionHref,
  actionLabel = "Coba lagi",
}: {
  title?: string;
  message: string;
  actionHref?: string;
  actionLabel?: string;
}) {
  return (
    <div className="rounded-3xl border border-clay/20 bg-clay/[0.045] px-6 py-10 text-center">
      <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-2xl bg-clay/10 text-clay">
        <AlertIcon className="h-5 w-5" />
      </div>
      <h3 className="font-display text-2xl text-ink">{title}</h3>
      <p className="mx-auto mt-2 max-w-lg text-sm leading-relaxed text-muted">{message}</p>
      {actionHref ? (
        <Link href={actionHref} className="btn-outline mt-6">
          {actionLabel}
        </Link>
      ) : null}
    </div>
  );
}

export function SkeletonCard() {
  return (
    <div className="card space-y-4 p-6">
      <div className="flex items-center justify-between">
        <div className="skeleton h-4 w-28" />
        <div className="skeleton h-4 w-16" />
      </div>
      <div className="flex items-center gap-6">
        <div className="skeleton h-10 w-20" />
        <div className="skeleton h-1 flex-1" />
        <div className="skeleton h-10 w-20" />
      </div>
      <div className="skeleton h-4 w-40" />
    </div>
  );
}

export function FieldHint({ children }: { children: ReactNode }) {
  return <p className="mt-1.5 text-xs leading-relaxed text-muted">{children}</p>;
}
