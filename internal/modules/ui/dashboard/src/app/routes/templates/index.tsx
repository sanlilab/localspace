import { createFileRoute } from "@tanstack/react-router"
import { z } from "zod"

import { profileSearch, tableSearch } from "@/components/data-table/search"
import { Profiles } from "@/features/profiles/components/profiles.container"
import { TemplatesPage } from "@/features/templates/components/templates-page"

export const Route = createFileRoute("/templates/")({
  validateSearch: z.object({ ...tableSearch, ...profileSearch }),
  component: Templates,
})

function Templates() {
  return (
    <>
      <TemplatesPage />
      <Profiles />
    </>
  )
}
