import { createFileRoute } from "@tanstack/react-router"
import { z } from "zod"

import { sharedSearch, tableSearch } from "@/components/data-table/search"
import { WorkspacesPage } from "@/features/workspaces/components/workspaces-page"

// The workspaces table and the shared instances table each keep their sort and filters in the URL.
export const Route = createFileRoute("/")({
  validateSearch: z.object({
    ...tableSearch,
    status: z.string().optional(),
    template: z.string().optional(),
    context: z.string().optional(),
    ...sharedSearch,
  }),
  component: WorkspacesPage,
})
