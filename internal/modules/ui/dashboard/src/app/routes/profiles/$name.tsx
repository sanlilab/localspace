import { createFileRoute } from "@tanstack/react-router"
import { z } from "zod"

import { tableSearch } from "@/components/data-table/search"
import { Profile } from "@/features/profiles/components/profile.container"

export const Route = createFileRoute("/profiles/$name")({
  validateSearch: z.object({ ...tableSearch, template: z.string().optional() }),
  component: ProfileRoute,
})

function ProfileRoute() {
  const { name } = Route.useParams()

  return <Profile name={name} />
}
