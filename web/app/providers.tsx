"use client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { ApiError, setUnauthorizedHandler } from "@/lib/api/client";
import { ToastProvider } from "@/components/ui";

export function Providers({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const [qc] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            retry: (n, err) => !(err instanceof ApiError && err.status < 500) && n < 2,
            refetchOnWindowFocus: true,
            staleTime: 1000,
          },
        },
      }),
  );
  useEffect(() => {
    setUnauthorizedHandler(() => {
      if (window.location.pathname === "/login") return;
      qc.clear();
      const next = encodeURIComponent(window.location.pathname + window.location.search);
      router.replace(`/login?next=${next}`);
    });
    return () => setUnauthorizedHandler(null);
  }, [qc, router]);
  return (
    <QueryClientProvider client={qc}>
      <ToastProvider>{children}</ToastProvider>
    </QueryClientProvider>
  );
}
