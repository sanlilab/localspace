import { Skeleton } from "skullet/react"

import { useSettings } from "@/api/settings"
import { useSetUsage } from "@/features/settings/api/settings"
import { SwitchField } from "@/features/settings/components/form-controls"
import { Section } from "@/features/settings/components/section"
import { sampleSettings } from "@/lib/samples"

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
    <SwitchField
      id="usage-record"
      label="Record usage"
      checked={record}
      pending={set.isPending}
      messages={{ off: "Not recording usage", on: "Recording usage" }}
      onSet={(on, outcome) => {
        set.mutate({ record: on }, outcome)
      }}
    >
      On by default.
    </SwitchField>
  )
}
