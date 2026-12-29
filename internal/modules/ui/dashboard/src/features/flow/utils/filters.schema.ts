import { z } from "zod"

/** hidden is a param that leaves a part out when it is false; the URL has it only then. */
const hidden = z
  .unknown()
  .optional()
  .transform((v) => (v === false ? false : undefined))

/** filtersSchema reads the filters from the URL; one that it cannot use is dropped. */
export const filtersSchema = z.object({
  /** running draws only what answers. */
  running: z
    .unknown()
    .optional()
    .transform((v) => (v === true ? true : undefined)),
  resources: hidden,
  /** remotes are what runs elsewhere. */
  remotes: hidden,
  /** workspace names the workspaces to draw, with the shared instances that they use; without it all are drawn. */
  workspace: z
    .unknown()
    .optional()
    .transform((v) => (Array.isArray(v) ? v.filter((w) => typeof w === "string") : undefined)),
})
