"use client";

import { Loader2 } from "lucide-react";
import { useAuthGuard } from "@/hooks/use-auth-guard";
import { DashboardLayout } from "@/components/dashboard-layout";

export default function AuthenticatedLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  const { status } = useAuthGuard();

  if (status !== "authenticated") {
    return (
      <div className="flex min-h-screen w-full items-center justify-center bg-slate-50 px-4">
        <div className="flex flex-col items-center gap-3 rounded-2xl border border-slate-200/80 bg-white px-8 py-6 shadow-sm ring-1 ring-slate-100">
          <Loader2 className="h-7 w-7 animate-spin text-emerald-600" />
          <p className="text-sm font-semibold text-slate-600">
            Memverifikasi sesi Anda...
          </p>
        </div>
      </div>
    );
  }

  return <DashboardLayout>{children}</DashboardLayout>;
}
