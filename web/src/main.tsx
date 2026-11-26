import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { RouterProvider } from "@tanstack/react-router"
import { ThemeProvider } from "next-themes"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"

import "./index.css"
import { startSession } from "@/api/session"
import { Toaster } from "@/components/ui/sonner"
import { TooltipProvider } from "@/components/ui/tooltip"
import { router } from "@/router"

const queries = new QueryClient({
  defaultOptions: {
    // The events stream refreshes what changed; a 401 means no session, which retrying does not fix.
    queries: { staleTime: 30_000, retry: false },
  },
})

const root = document.getElementById("root")
if (root === null) {
  throw new Error("index.html has no #root")
}

// A failed session start leaves the page signed out, which tells the user to run lo ui.
await startSession().catch(() => undefined)

createRoot(root).render(
  <StrictMode>
    <ThemeProvider
      attribute="class"
      defaultTheme="system"
      enableSystem
      disableTransitionOnChange
    >
      <QueryClientProvider client={queries}>
        <TooltipProvider>
          <RouterProvider router={router} />
          <Toaster />
        </TooltipProvider>
      </QueryClientProvider>
    </ThemeProvider>
  </StrictMode>
)
