import { useProfiles } from "@/api/profiles.hook"
import { useTemplates } from "@/api/templates"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { ProfilesCard } from "@/features/profiles/components/profiles.card"
import { partsOf, usable } from "@/utils/profile-parts.util"

/** Profiles is the card with the profiles that lo found in the templates; there is none without a profile. */
export function Profiles() {
  const profiles = useProfiles()
  const templates = useTemplates()

  if (profiles.error) {
    return (
      <Alert variant="destructive">
        <AlertTitle>Could not read the profiles</AlertTitle>
        <AlertDescription>{profiles.error.message}</AlertDescription>
      </Alert>
    )
  }

  if (profiles.data === undefined || profiles.data.length === 0 || templates.data === undefined) {
    return null
  }

  const known = templates.data
  const rows = profiles.data.map((p) => {
    const parts = partsOf(p, known)

    return {
      name: p.name,
      templates: p.templates.map((t) => t.template),
      services: parts.flatMap((t) => t.services),
      resources: parts.flatMap((t) => t.resources),
      usable: usable(p, known),
    }
  })

  return <ProfilesCard profiles={rows} />
}
