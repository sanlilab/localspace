import type { Sharable } from "@/features/new-workspace/utils/sharing"
import type * as c from "@/types/api"
import type { PartService } from "@/utils/profile-parts.types"

/** Plan is what the form makes: one workspace of a template, or one of each template of a profile. */
export type Plan = {
  /** parts are the templates with only what each workspace gets. */
  parts: c.TemplateSummary[]
} & (
  | {
      from: "template"
      template: c.TemplateSummary
      /** sharable are the services that the picked branches let the workspace share. */
      sharable: Sharable[]
    }
  | {
      from: "profile"
      profile: c.Profile
      /** services are those of all the parts, with why each comes. */
      services: PartService[]
    }
)
