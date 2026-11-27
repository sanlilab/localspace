import { createRouter, RouterProvider } from "@tanstack/react-router"

import { routeTree } from "@/app/route-tree.gen"

// The routes are the files under app/routes; @tanstack/router-plugin writes route-tree.gen.ts from them.
const router = createRouter({ routeTree, defaultPreload: "intent" })

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router
  }
}

/** AppRouter renders the page the URL names. */
export function AppRouter() {
  return <RouterProvider router={router} />
}
