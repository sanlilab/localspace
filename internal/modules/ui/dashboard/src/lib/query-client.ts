import { QueryClient } from "@tanstack/react-query"

/** queryClient is the page's one cache of what the API answered. */
export const queryClient = new QueryClient({
  defaultOptions: {
    // The events stream refreshes what changed; a 401 means no session, which retrying does not fix.
    queries: { staleTime: 30_000, retry: false },
  },
})
