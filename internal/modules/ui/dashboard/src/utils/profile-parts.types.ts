import type * as c from "@/types/api"

/** RunsHere says a service runs on this machine, not on a remote. */
export type RunsHere = (service: c.TemplateService) => boolean

/** PartService is a service that a profile brings from a template. */
export interface PartService {
  template: string
  service: c.TemplateService
  /** by are the services that need it; none for a service that lists the profile itself. */
  by: string[]
}

/** PartResource is a resource that the services of a profile use. */
export interface PartResource {
  template: string
  resource: c.TemplateResource
  /** by are the services that use it. */
  by: string[]
}
