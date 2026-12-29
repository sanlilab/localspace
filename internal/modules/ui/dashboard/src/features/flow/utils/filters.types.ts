import type { z } from "zod"

import type { filtersSchema } from "@/features/flow/utils/filters.schema"

/** Filters are what the flow page leaves out; the URL keeps them. */
export type Filters = Partial<z.infer<typeof filtersSchema>>
