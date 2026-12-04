import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { ThemeProvider } from "next-themes"
import { StrictMode, type ReactNode } from "react"

import { DomainsGuard } from "@/components/domains-guard"
import { DownGuard } from "@/components/down-guard"
import { StartGuard } from "@/components/start-guard"
import { Toaster } from "@/components/ui/sonner"
import { TooltipProvider } from "@/components/ui/tooltip"
import { seedQueries } from "@/lib/preload"

const queries = new QueryClient({
  defaultOptions: {
    // The events stream refreshes what changed; a 401 means no session, which retrying does not fix.
    queries: { staleTime: 30_000, retry: false },
  },
})
seedQueries(queries)

/** AppProvider is what every page runs in: the theme, the query cache, the warnings before a start and a stop, tooltips and toasts. */
export function AppProvider({ children }: { children: ReactNode }) {
  return (
    <StrictMode>
      <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
        <QueryClientProvider client={queries}>
          <TooltipProvider>
            <StartGuard>
              <DomainsGuard>
                <DownGuard>{children}</DownGuard>
              </DomainsGuard>
            </StartGuard>
            <Toaster />
          </TooltipProvider>
        </QueryClientProvider>
      </ThemeProvider>
    </StrictMode>
  )
}
