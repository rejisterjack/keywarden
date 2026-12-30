"use client";

import { useRouter } from "next/navigation";
import { useEffect, useTransition } from "react";

export function Refresh({ auto = false }: { auto?: boolean }) {
  const router = useRouter();
  const [pending, start] = useTransition();
  useEffect(() => {
    if (!auto) return;
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") router.refresh();
    }, 5000);
    return () => clearInterval(timer);
  }, [auto, router]);
  return (
    <button type="button" className="ghost" disabled={pending} onClick={() => start(() => router.refresh())}>
      {pending ? "Refreshing…" : "Refresh"}
    </button>
  );
}
