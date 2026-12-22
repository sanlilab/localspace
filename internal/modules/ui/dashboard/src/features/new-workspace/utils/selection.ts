import type * as c from "@/types/api"

/** RunsHere says a service runs on this machine by the form, not on a remote. */
type RunsHere = (service: c.TemplateService) => boolean

/** Unmet is a selected service and the services it needs that the workspace would not have. */
export interface Unmet {
  service: string
  needs: string[]
}

/** only is template as a workspace without the services in omit gets it: what the services that stay use. */
export function only(template: c.TemplateSummary, omit: string[]): c.TemplateSummary {
  if (omit.length === 0) {
    return template
  }

  const has = (service: string) => !omit.includes(service)
  const services = template.services.filter((s) => has(s.name))
  const packages = (template.packages ?? []).filter((p) => p.consumers.some((s) => has(s)))
  const repos = new Set([...services, ...packages].map((x) => x.repo))

  return {
    ...template,
    services,
    packages,
    repos: template.repos.filter((r) => repos.has(r)),
    resources: template.resources.filter((r) => r.usedBy.some((s) => has(s))),
  }
}

/**
 * unmet lists what the services that stay need of those in omit. A needed service whose template default is a remote
 * is not one: lo reads it there and gets nothing of it.
 */
export function unmet(template: c.TemplateSummary, omit: string[], here: RunsHere): Unmet[] {
  const missing = new Set(
    template.services.filter((s) => omit.includes(s.name) && s.defaultRemote === undefined).map((s) => s.name)
  )

  return only(template, omit)
    .services.filter((s) => here(s))
    .map((s) => ({ service: s.name, needs: (s.needs ?? []).filter((n) => missing.has(n)) }))
    .filter((u) => u.needs.length > 0)
}

/** withNeeds is omit without what the services that stay need, and what that needs in turn. */
export function withNeeds(template: c.TemplateSummary, omit: string[], here: RunsHere): string[] {
  const needed = unmet(template, omit, here).flatMap((u) => u.needs)

  return needed.length === 0
    ? omit
    : withNeeds(
        template,
        omit.filter((s) => !needed.includes(s)),
        here
      )
}
