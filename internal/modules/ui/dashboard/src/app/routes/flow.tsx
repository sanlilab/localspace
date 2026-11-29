import { createFileRoute } from "@tanstack/react-router"

import { FlowPage } from "@/features/flow/components/flow-page"

export const Route = createFileRoute("/flow")({ component: FlowPage })
