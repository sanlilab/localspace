import { createFileRoute, redirect } from "@tanstack/react-router"

export const Route = createFileRoute("/settings/")({
  beforeLoad: () => {
    // The settings live in sections, each its own path; the bare page opens the first.
    // oxlint-disable-next-line typescript/only-throw-error -- TanStack Router redirects by throwing its redirect.
    throw redirect({ to: "/settings/$section", params: { section: "public-urls" } })
  },
})
