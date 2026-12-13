"use client";

import { useEffect, useState } from "react";

export type Countdown = {
  /** Remaining milliseconds, or null before the first client tick. */
  remaining: number | null;
  minutes: number;
  seconds: number;
  expired: boolean;
  urgent: boolean;
};

/**
 * Ticks a countdown against an absolute timestamp. The first render returns
 * `remaining: null` so server-rendered markup and the client's first paint agree
 * (hydrating a live clock is a classic mismatch source).
 */
export function useCountdown(target: string | null | undefined): Countdown {
  const [remaining, setRemaining] = useState<number | null>(null);

  useEffect(() => {
    if (!target) {
      setRemaining(null);
      return;
    }
    const targetMs = new Date(target).getTime();
    if (Number.isNaN(targetMs)) {
      setRemaining(null);
      return;
    }

    const update = () => setRemaining(Math.max(0, targetMs - Date.now()));
    update();
    const timer = window.setInterval(update, 500);
    return () => window.clearInterval(timer);
  }, [target]);

  const safe = remaining ?? 0;
  const totalSeconds = Math.ceil(safe / 1000);

  return {
    remaining,
    minutes: Math.floor(totalSeconds / 60),
    seconds: totalSeconds % 60,
    expired: remaining !== null && safe <= 0,
    urgent: remaining !== null && safe > 0 && safe <= 5 * 60 * 1000,
  };
}
