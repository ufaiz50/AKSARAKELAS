"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { auth } from "@/lib/auth";
import { trySilentRefresh } from "@/lib/api/client";

export type AuthGuardStatus = "checking" | "authenticated" | "unauthenticated";

export function useAuthGuard(): { status: AuthGuardStatus } {
  const router = useRouter();
  const [status, setStatus] = useState<AuthGuardStatus>("checking");

  useEffect(() => {
    let active = true;

    async function verifyAuth() {
      if (auth.isAuthenticated()) {
        await Promise.resolve();
        if (active) setStatus("authenticated");
        return;
      }

      if (auth.isTokenSession()) {
        auth.clear();
        if (active) {
          setStatus("unauthenticated");
          router.replace("/join?expired=1");
        }
        return;
      }

      let exitedImpersonation = false;
      if (auth.isImpersonating()) {
        const restored = auth.stopImpersonation();
        exitedImpersonation = restored;
        if (restored && auth.isAuthenticated()) {
          await Promise.resolve();
          if (active) {
            setStatus("authenticated");
            router.replace("/teachers");
          }
          return;
        }
        if (!restored) {
          auth.clear();
        }
      }

      const refreshed = await trySilentRefresh();
      if (!active) return;

      if (refreshed && auth.isAuthenticated()) {
        setStatus("authenticated");
        if (exitedImpersonation) {
          router.replace("/teachers");
        }
        return;
      }

      auth.clear();
      setStatus("unauthenticated");
      router.replace("/login");
    }

    void verifyAuth();
    return () => {
      active = false;
    };
  }, [router]);

  return { status };
}
