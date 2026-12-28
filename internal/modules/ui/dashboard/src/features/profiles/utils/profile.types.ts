import type * as c from "@/types/api"

/** ProfileRow is a profile in the list of them. */
export interface ProfileRow {
  name: string
  templates: string[]
  /** services and resources are all that it brings, what its services need included. */
  services: c.TemplateService[]
  resources: c.TemplateResource[]
  /** usable is false when a template has problems, so that no workspace can be made of it. */
  usable: boolean
}
