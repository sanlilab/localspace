import { toast } from "sonner"
import { Skeleton } from "skullet/react"

import { useSettings } from "@/api/settings"
import { useSetUsage } from "@/features/settings/api/settings"
import { Section } from "@/features/settings/components/section"
import { sampleSettings } from "@/lib/samples"
import { Field, FieldContent, FieldDescription, FieldLabel } from "@/components/ui/field"
import { Switch } from "@/components/ui/switch"

/**
 * UsageSection is the switch for recording what workspaces use: the memory of their services and resources, and the
 * disk of their worktrees and volumes.
 */
export function UsageSection() {
  const settings = useSettings()

  return (
    <Section
      title="Usage history"
      description="localspace records what each workspace's services, resources, worktrees and volumes use, to show each template's averages and to ask before starting one this machine has too little free memory or disk for. Off, nothing is recorded, shown or asked."
    >
      <Skeleton data={settings.data} sample={sampleSettings} label="Loading the settings">
        {(s) => <RecordField record={s.usage.record} />}
      </Skeleton>
    </Section>
  )
}

function RecordField({ record }: { record: boolean }) {
  const set = useSetUsage()

  return (
    <Field orientation="horizontal">
      <Switch
        id="usage-record"
        checked={record}
        disabled={set.isPending}
        onCheckedChange={(on) => {
          set.mutate(
            { record: on },
            {
              onSuccess: () => {
                toast.success(on ? "Recording usage" : "Not recording usage")
              },
              onError: (error) => {
                toast.error(error.message)
              },
            }
          )
        }}
      />
      <FieldContent>
        <FieldLabel htmlFor="usage-record">Record usage</FieldLabel>
        <FieldDescription>On by default.</FieldDescription>
      </FieldContent>
    </Field>
  )
}
