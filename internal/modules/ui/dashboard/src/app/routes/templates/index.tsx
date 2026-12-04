import { createFileRoute } from "@tanstack/react-router"
import { z } from "zod"

import { tableSearch } from "@/components/data-table/search"
import { TemplatesPage } from "@/features/templates/components/templates-page"

export const Route = createFileRoute("/templates/")({ validateSearch: z.object(tableSearch), component: TemplatesPage })
