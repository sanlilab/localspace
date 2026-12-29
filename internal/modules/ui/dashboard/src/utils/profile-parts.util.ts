import type * as c from "@/types/api"
import type { PartResource, PartService, RunsHere } from "@/utils/profile-parts.types"
import { only } from "@/utils/selection.util"

const byTemplate: RunsHere = (s) => s.defaultRemote === undefined

/** inProfile says a service, or its template for all of them, lists the profile. */
function inProfile(service: c.TemplateService, profile: string) {
  return service.profiles?.includes(profile) === true
}

/** usable says each template of a profile can make a workspace; one with problems cannot. */
export function usable(profile: c.Profile, templates: c.TemplateSummary[]) {
  return profile.templates.every((p) => templates.some((t) => t.name === p.template && t.problems === 0))
}

/**
 * partsOf gives each template of a profile with only what its workspace gets, as the core decides it
 * (internal/core/profile.go): the services that list the profile, which run here also when the template keeps them on
 * a remote, and what those need. A service on a remote needs nothing. A template that lists the profile itself is
 * brought as it is.
 */
export function partsOf(profile: c.Profile, templates: c.TemplateSummary[], here = byTemplate): c.TemplateSummary[] {
  return templates
    .filter((t) => profile.templates.some((p) => p.template === t.name))
    .map((t) => {
      if (profile.templates.some((p) => p.template === t.name && p.all === true)) {
        return t
      }

      const services = t.services.map((s) => (inProfile(s, profile.name) ? { ...s, defaultRemote: undefined } : s))
      const brought = new Set(services.filter((s) => inProfile(s, profile.name)).map((s) => s.name))

      // A set also goes over what joins it meanwhile, so the needs of a needed service come too.
      for (const name of brought) {
        const service = services.find((s) => s.name === name)
        if (service !== undefined && here(service)) {
          for (const need of service.needs ?? []) {
            brought.add(need)
          }
        }
      }

      return only(
        { ...t, services },
        services.map((s) => s.name).filter((name) => !brought.has(name))
      )
    })
}

/** servicesOf are the services of the parts of a profile, each with why it is there. */
export function servicesOf(profile: string, parts: c.TemplateSummary[], here = byTemplate): PartService[] {
  return parts.flatMap((t) =>
    t.services.map((service) => ({
      template: t.name,
      service,
      by: inProfile(service, profile)
        ? []
        : t.services.filter((s) => here(s) && s.needs?.includes(service.name) === true).map((s) => s.name),
    }))
  )
}

/** resourcesOf are the resources of the parts of a profile, each with the services of its part that use it. */
export function resourcesOf(parts: c.TemplateSummary[]): PartResource[] {
  return parts.flatMap((t) =>
    t.resources.map((resource) => ({
      template: t.name,
      resource,
      by: resource.usedBy.filter((name) => t.services.some((s) => s.name === name)),
    }))
  )
}
