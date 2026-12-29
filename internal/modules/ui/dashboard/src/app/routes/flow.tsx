import { createFileRoute } from "@tanstack/react-router"

import { FlowPage } from "@/features/flow/components/flow-page"
import { filtersSchema } from "@/features/flow/utils/filters.schema"

export const Route = createFileRoute("/flow")({ validateSearch: filtersSchema, component: FlowPage })
