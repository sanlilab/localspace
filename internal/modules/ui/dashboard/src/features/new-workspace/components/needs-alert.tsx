import { TriangleAlertIcon } from "lucide-react"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import type { Unmet } from "@/features/new-workspace/utils/selection"

interface NeedsAlertProps {
  unmet: Unmet[]
  /** add are all the services that onAdd selects, those that the needed ones need included. */
  add: string[]
  onAdd: () => void
}

/** NeedsAlert says which selected services need others that are not selected, and offers to select those too. */
export function NeedsAlert({ unmet, add, onAdd }: NeedsAlertProps) {
  return (
    <Alert>
      <TriangleAlertIcon />
      <AlertTitle>{unmet.map((u) => `${u.service} needs ${u.needs.join(" and ")}`).join("; ")}</AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-2">
        If you go on without, the variables that read what is missing are not set, and the service may not work.
        <Button type="button" variant="outline" size="sm" onClick={onAdd}>
          Add {add.join(" and ")} too
        </Button>
      </AlertDescription>
    </Alert>
  )
}
