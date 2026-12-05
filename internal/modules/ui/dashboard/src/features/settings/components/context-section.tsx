import { Skeleton } from "skullet/react"
import { useState } from "react"

import { useSettings } from "@/api/settings"
import { Button } from "@/components/ui/button"
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { useSetContext } from "@/features/settings/api/settings"
import { Section } from "@/features/settings/components/section"
import { sampleSettings } from "@/lib/samples"
import { toasts } from "@/lib/toasts"

/**
 * ContextSection is the pattern that takes the development context of a workspace from the branch of its git
 * worktree. A workspace made with lo new gets its context from --context or --match instead.
 */
export function ContextSection() {
  const settings = useSettings()

  return (
    <Section
      title="Development context"
      description="A development context, such as a ticket key, pairs the workspaces of related repositories. An external source with context: same reaches the workspace of another template that has the same context."
    >
      <Skeleton data={settings.data} sample={sampleSettings} label="Loading the settings">
        {(s) => <PatternField key={s.context.pattern} pattern={s.context.pattern} />}
      </Skeleton>
    </Section>
  )
}

function PatternField({ pattern }: { pattern: string }) {
  const set = useSetContext()
  const [value, setValue] = useState(pattern)

  return (
    <Field>
      <FieldLabel htmlFor="context-pattern">Context pattern</FieldLabel>
      <div className="flex max-w-xl gap-2">
        <Input
          id="context-pattern"
          className="font-mono"
          placeholder="[A-Z]+-\d+"
          value={value}
          onChange={(e) => {
            setValue(e.target.value)
          }}
        />
        <Button
          disabled={set.isPending || value === pattern}
          onClick={() => {
            set.mutate(
              { pattern: value.trim() },
              toasts(value.trim() === "" ? "No context from branches" : "Context pattern saved")
            )
          }}
        >
          Save
        </Button>
      </div>
      <FieldDescription>
        A regular expression. The first match in the branch name of a worktree is the context of its workspace. Empty
        gives no context.
      </FieldDescription>
    </Field>
  )
}
