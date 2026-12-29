import { z } from "zod"

/** off is a switch that is on unless the URL says false. */
const off = z
  .unknown()
  .optional()
  .transform((v) => (v === false ? false : undefined))

/** filtersSchema reads the filters from the URL; one that it cannot use is dropped. */
export const filtersSchema = z.object({
  /** running is false to draw what is stopped too. */
  running: off,
  resources: off,
  remotes: off,
  external: off,
  /** workspace names the workspaces to draw, with the shared instances that they use; without it all are drawn. */
  workspace: z
    .unknown()
    .optional()
    .transform((v) => (Array.isArray(v) ? v.filter((w) => typeof w === "string") : undefined)),
})
