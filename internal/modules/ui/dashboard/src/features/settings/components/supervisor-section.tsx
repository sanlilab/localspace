import { Skeleton } from "skullet/react"

import { useSettings } from "@/api/settings"
import { useSetNotify, useSetSupervisor } from "@/features/settings/api/settings"
import { SwitchField } from "@/features/settings/components/form-controls"
import { Section } from "@/features/settings/components/section"
import { sampleSettings } from "@/lib/samples"
import type * as c from "@/types/api"

/**
 * SupervisorSection is what keeps services running: the switch that installs the supervisor as a service that starts
 * at login, and the switch for the desktop notifications it shows.
 */
export function SupervisorSection() {
  const settings = useSettings()

  return (
    <Skeleton data={settings.data} sample={sampleSettings} label="Loading the settings">
      {(s) => (
        <div className="flex flex-col gap-6">
          <Section
            title="Supervisor"
            description="Starts a service again when it exits, checks the health of services, and stops one that uses more memory than its limit. lo ui and lo mcp run it while they are open. As a service of your login, it also runs when they are closed."
          >
            <ServiceField service={s.supervisor} />
          </Section>
          <Section
            title="Notifications"
            description="A desktop notification tells you when a service fails after its restarts, turns unhealthy, uses more memory than its limit, or is healthy again."
          >
            <NotifyField enabled={s.notify.enabled} />
          </Section>
        </div>
      )}
    </Skeleton>
  )
}

function ServiceField({ service }: { service: c.SupervisorService }) {
  const set = useSetSupervisor()

  return (
    <SwitchField
      id="supervisor-service"
      label="Start at login"
      checked={service.installed}
      pending={set.isPending || !service.supported}
      messages={{ off: "Supervisor service removed", on: "Supervisor service installed" }}
      onSet={(on, outcome) => {
        set.mutate({ installed: on }, outcome)
      }}
    >
      {service.supported
        ? `Installs ${service.kind ?? "a service"} to run lo supervise when you log in, and again when it exits.`
        : (service.note ?? "This machine cannot run a login service.")}{" "}
      {service.running ? "A supervisor runs now." : "No supervisor runs now."}
    </SwitchField>
  )
}

function NotifyField({ enabled }: { enabled: boolean }) {
  const set = useSetNotify()

  return (
    <SwitchField
      id="notify-enabled"
      label="Show notifications"
      checked={enabled}
      pending={set.isPending}
      messages={{ off: "Notifications off", on: "Notifications on" }}
      onSet={(on, outcome) => {
        set.mutate({ enabled: on }, outcome)
      }}
    >
      On by default. Needs osascript on macOS and notify-send on Linux.
    </SwitchField>
  )
}
