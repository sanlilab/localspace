import { useProfiles } from "@/api/profiles.hook"
import { useTemplates } from "@/api/templates"
import { BackLink } from "@/components/back-link"
import { EmptyState } from "@/components/empty-state"
import { Spinner } from "@/components/ui/spinner"
import { ProfileBlock } from "@/features/profiles/components/profile.block"
import { partsOf, resourcesOf, servicesOf, usable } from "@/utils/profile-parts.util"

/** Profile is the page of one profile: what its workspaces get of each template. */
export function Profile({ name }: { name: string }) {
  const profiles = useProfiles()
  const templates = useTemplates()
  const error = profiles.error ?? templates.error

  if (error) {
    return <EmptyState title="Could not read the profiles">{error.message}</EmptyState>
  }

  if (profiles.data === undefined || templates.data === undefined) {
    return <Spinner />
  }

  const profile = profiles.data.find((p) => p.name === name)
  if (profile === undefined) {
    return (
      <EmptyState title={`No profile ${name}`}>
        A service is in a profile when it, or its template, lists the profile under <code>profiles</code>.
      </EmptyState>
    )
  }

  const parts = partsOf(profile, templates.data)

  return (
    <>
      <BackLink to="/templates">Templates</BackLink>
      <ProfileBlock
        name={name}
        templates={profile.templates.map((t) => t.template)}
        usable={usable(profile, templates.data)}
        services={servicesOf(name, parts)}
        resources={resourcesOf(parts)}
      />
    </>
  )
}
