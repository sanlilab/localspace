import { Controller, type Control } from "react-hook-form"

import { RemoteChoice } from "@/components/remote-choice"
import type * as c from "@/types/api"
import type { Form } from "@/features/new-workspace/utils/form"
import { templateChoice } from "@/utils/remote-pick"

interface UnitRemoteProps {
  control: Control<Form>
  /** unit is a service or a resource of the template. */
  unit: c.TemplateService | c.TemplateResource
  /** declared are the attributes the unit has when it runs here. */
  declared?: string[]
  /** labeled names the unit above its choice, where the row does not. */
  labeled?: boolean
  /** id prefixes the ids of the controls, where the unit's name is not enough. */
  id?: string
}

/** UnitRemote is the form's choice of where one service or resource runs; the template's default is preselected. */
export function UnitRemote({ control, unit, declared, labeled = false, id = `remote-${unit.name}` }: UnitRemoteProps) {
  return (
    <Controller
      control={control}
      name={`remote.${unit.name}`}
      render={({ field }) => (
        <div className="flex flex-col gap-1">
          {labeled && (
            <label htmlFor={id} className="text-xs font-medium">
              {unit.name}
            </label>
          )}
          <RemoteChoice
            id={id}
            unit={unit.name}
            remotes={unit.remotes ?? []}
            declared={declared}
            value={field.value ?? templateChoice(unit.defaultRemote)}
            onChange={field.onChange}
          />
        </div>
      )}
    />
  )
}
