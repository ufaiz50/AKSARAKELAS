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
      <div className="flex min-h-screen w-full items-center justify-center bg-[#FAF7F2] px-4">
        <div className="flex flex-col items-center gap-3 rounded-2xl border border-[#E7DFD3] bg-white px-8 py-6 shadow-sm">
          <Loader2 className="size-7 animate-spin text-[#C2410C]" />
          <p className="text-sm font-semibold text-[#57534E]">
            Memverifikasi sesi Anda...
          </p>
        </div>
      </div>
    );
  }

  return <DashboardLayout>{children}</DashboardLayout>;
}
