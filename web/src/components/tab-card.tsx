import type { ReactNode } from "react"

import { Card, CardContent } from "@/components/ui/card"

/** TabCard frames a tab's content the way every other table on the dashboard is framed. */
export function TabCard({ children }: { children: ReactNode }) {
  return (
    <Card>
      <CardContent className="flex flex-col gap-4">{children}</CardContent>
    </Card>
  )
}
