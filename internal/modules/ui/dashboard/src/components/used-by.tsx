import type * as c from "@/types/api"
import { frameworkLabel } from "@/components/framework-logo"
import { UnitLogos } from "@/components/unit-logos"

/** UsedBy is the services that use a resource or run from a repo, in the same logo cell every table lists services with. */
export function UsedBy({ names, services }: { names: string[]; services: c.TemplateService[] }) {
  if (names.length === 0) {
    return <span className="text-xs text-muted-foreground">no service</span>
  }

  return (
    <UnitLogos
      items={names.map((n) => {
        const s = services.find((x) => x.name === n)

        return { key: n, label: `${n} · ${frameworkLabel(s?.framework, s?.run)}`, framework: s?.framework, run: s?.run }
      })}
      count={names.length}
    />
  )
}
