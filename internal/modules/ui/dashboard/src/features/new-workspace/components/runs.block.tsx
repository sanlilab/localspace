import { HomeIcon } from "lucide-react"
import type { Control } from "react-hook-form"

import { UnitRemote } from "@/features/new-workspace/components/unit-remote"
import type { Form } from "@/features/new-workspace/utils/form"
import type * as c from "@/types/api"

/**
 * Runs is where a service runs. A service that its template gives no remote runs here, and gets no choice; a URL for
 * it is entered later, with `lo set` or Set on its page.
 */
export function Runs({ service: s, control }: { service: c.TemplateService; control: Control<Form> }) {
  if ((s.remotes ?? []).length === 0) {
    return (
      <span className="flex items-center gap-1.5 text-sm text-muted-foreground">
        <HomeIcon className="size-4" />
        Local
      </span>
    )
  }

  return <UnitRemote control={control} unit={s} declared={s.attrs} />
}
