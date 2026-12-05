"use client";

import * as React from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

export function QueryProvider({ children }: { children: React.ReactNode }) {
  const [client] = React.useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            // Nothing is cached as fresh: moving to another page mounts a
            // query again, and a 30 second window meant a post liked on the
            // feed was still missing from the Likes tab after navigating to it.
            // Every mount refetches, so a route change always shows server
            // state; the previous data stays on screen while it loads.
            staleTime: 0,
            gcTime: 5 * 60_000,
            refetchOnWindowFocus: false,
            retry: (failureCount, error) => {
              // A down gateway or a revoked session will not fix itself on retry.
              const code = (error as { code?: string }).code;
              if (code === "GATEWAY_DOWN" || code === "UNAUTHENTICATED") return false;
              return failureCount < 2;
            },
          },
          mutations: { retry: 0 },
        },
      }),
  );

  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}