import { Link } from "@tanstack/react-router"
import { CircleCheckIcon, LayoutTemplateIcon, PlusIcon } from "lucide-react"

import type * as c from "@/types/api"
import { Tag } from "@/components/tone-tag"
import { Button } from "@/components/ui/button"
import { UsageTotals } from "@/features/templates/components/usage-totals"
import { ProblemsDialog } from "@/features/templates/components/problems-dialog"

/** TemplateHeader is the template's name, whether it is valid, where it lives, and what to do with it. */
export function TemplateHeader({ template: t }: { template: c.TemplateSummary }) {
  return (
    <div className="flex flex-wrap items-center gap-4">
      <span className="flex size-10 items-center justify-center rounded-lg bg-indigo-500/10 text-indigo-600 dark:text-indigo-400">
        <LayoutTemplateIcon className="size-5" />
      </span>
      <div className="flex min-w-0 flex-col gap-1">
        <div className="flex items-center gap-3">
          <h1 className="font-heading text-2xl font-semibold">{t.name}</h1>
          {t.problems === 0 && (
            <Tag tone="ok">
              <CircleCheckIcon />
              valid
            </Tag>
          )}
        </div>
        <p className="truncate text-sm text-muted-foreground" title={t.dir}>
          {t.dir}
        </p>
        {t.usage && <UsageTotals usage={t.usage} />}
      </div>
      <div className="ml-auto">
        {t.problems > 0 ? (
          <ProblemsDialog template={t.name} count={t.problems} />
        ) : (
          <Button asChild>
            <Link to="/new" search={{ template: t.name }}>
              <PlusIcon data-icon="inline-start" />
              New workspace
            </Link>
          </Button>
        )}
      </div>
    </div>
  )
}
