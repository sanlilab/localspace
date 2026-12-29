import { QueryClientProvider } from "@tanstack/react-query"
import { ThemeProvider } from "next-themes"
import { StrictMode, type ReactNode } from "react"

import { DomainsGuard } from "@/components/domains-guard"
import { DownGuard } from "@/components/down-guard"
import { KeptWorktreesProvider } from "@/components/kept-worktrees.provider"
import { NeedsGuard } from "@/components/needs-guard"
import { StartGuard } from "@/components/start-guard"
import { Toaster } from "@/components/ui/sonner"
import { queryClient } from "@/lib/query-client"
import { TooltipProvider } from "@/components/ui/tooltip"

/** AppProvider is what every page runs in: the theme, the query cache, the warnings before a start and a stop, what a removal kept, tooltips and toasts. */
export function AppProvider({ children }: { children: ReactNode }) {
  return (
    <StrictMode>
      <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
        <QueryClientProvider client={queryClient}>
          <TooltipProvider>
            <StartGuard>
              <DomainsGuard>
                <NeedsGuard>
                  <DownGuard>
                    <KeptWorktreesProvider>{children}</KeptWorktreesProvider>
                  </DownGuard>
                </NeedsGuard>
              </DomainsGuard>
            </StartGuard>
            <Toaster />
          </TooltipProvider>
        </QueryClientProvider>
      </ThemeProvider>
    </StrictMode>
  )
}
