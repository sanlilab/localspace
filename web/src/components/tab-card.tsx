import type { ReactNode } from "react"

import { Card, CardContent } from "@/components/ui/card"
import { cn } from "@/lib/utils"

/**
 * TabCard frames a tab's content the way every other table on the dashboard is framed. flush runs a table to the
 * card's edges; what sits above it keeps the card's padding with px-(--card-spacing).
 */
export function TabCard({ children, flush = false }: { children: ReactNode; flush?: boolean }) {
  return (
    <Card>
      <CardContent className={cn("flex flex-col gap-4", flush && "card-flush")}>{children}</CardContent>
    </Card>
  )
}
