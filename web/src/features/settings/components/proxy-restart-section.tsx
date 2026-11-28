import { RotateCwIcon } from "lucide-react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import { BusyIcon } from "@/components/ui/spinner"
import { useRestartProxy } from "@/features/settings/api/settings"
import { Section } from "@/features/settings/components/section"
import type * as c from "@/types/api"

/** ProxyRestartSection is lo proxy restart: new containers for the proxy and the DNS server, on the same ports. */
export function ProxyRestartSection() {
  const restart = useRestartProxy()

  return (
    <Section
      title="Proxy"
      description="The proxy and the DNS server run in containers of their own. Restarting makes them anew on the same ports; public URLs stop answering for a few seconds, and the CA stays."
    >
      <Button
        variant="outline"
        disabled={restart.isPending}
        onClick={() => {
          restart.mutate(undefined, {
            onSuccess: (r) => {
              toast.success(outcome(r))
            },
            onError: (error) => {
              toast.error(error.message)
            },
          })
        }}
      >
        <BusyIcon busy={restart.isPending} data-icon="inline-start">
          <RotateCwIcon data-icon="inline-start" />
        </BusyIcon>
        Restart the proxy
      </Button>
    </Section>
  )
}

function outcome(r: c.ProxyRestart) {
  if (!r.proxy) {
    return r.dns
      ? "DNS server restarted; no running service is exposed, so no proxy runs"
      : "No running service is exposed, so no proxy runs"
  }

  return r.dns ? "Proxy and DNS server restarted" : "Proxy restarted"
}
