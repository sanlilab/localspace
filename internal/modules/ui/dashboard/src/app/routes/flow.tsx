import { createFileRoute } from "@tanstack/react-router"

import { FlowPage } from "@/features/flow/components/flow-page"
import { FlowProblem } from "@/features/flow/components/flow-problem.block"
import { filtersSchema } from "@/features/flow/utils/filters.schema"

export const Route = createFileRoute("/flow")({
  validateSearch: filtersSchema,
  component: FlowPage,
  // What the page throws while it draws ends here, instead of in an empty page.
  errorComponent: ({ error, reset }) => <FlowProblem error={error} onRetry={reset} />,
})
