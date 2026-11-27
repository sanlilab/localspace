import { createFileRoute } from "@tanstack/react-router"

import { SettingsPage } from "@/features/settings/components/settings-page"

export const Route = createFileRoute("/settings/$section")({ component: Settings })

function Settings() {
  const { section } = Route.useParams()

  return <SettingsPage section={section} />
}
