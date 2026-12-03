import { useState, type ReactNode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

import { EditorPreferencesProvider } from "./EditorPreferencesProvider";
import { ThemeProvider } from "./ThemeProvider";

export function AppProviders({ children }: { children: ReactNode }) {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            retry: 1,
            refetchOnWindowFocus: false,
            staleTime: 5_000,
          },
        },
      }),
  );

  return (
    <ThemeProvider>
      <EditorPreferencesProvider>
        <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
      </EditorPreferencesProvider>
    </ThemeProvider>
  );
}
