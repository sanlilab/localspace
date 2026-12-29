import { TableHead, TableHeader, TableRow } from "@/components/ui/table"
import type * as c from "@/types/api"

/**
 * wide, narrow and dense are the widths that the tables of the template page share, so their columns line up. The
 * averages and the profiles are columns that only some templates have, and the others make room for them.
 */
const wide = { name: "w-[24%]", source: "w-[32%]", detail: "w-[12%]" }
const narrow = { name: "w-[24%]", source: "w-[22%]", detail: "w-[12%]", average: "w-[10%]", profiles: "w-[20%]" }
const dense = { name: "w-[20%]", source: "w-[18%]", detail: "w-[8%]", average: "w-[8%]", profiles: "w-[20%]" }

/** hasProfiles says some service of a template lists a profile. */
export function hasProfiles(template: c.TemplateSummary) {
  return template.services.some((s) => (s.profiles ?? []).length > 0)
}

interface UnitTableHeadProps {
  template: c.TemplateSummary
  name: string
  source: string
  detail: string
  /** profiles adds their column, which only the services have. */
  profiles?: boolean
}

/**
 * UnitTableHead is the head of the template page's tables: the name, the source (or who uses it) and one detail, then
 * the averages' columns when the template has recorded usage, the profiles of the services, and the tags.
 */
export function UnitTableHead({ template, name, source, detail, profiles = false }: UnitTableHeadProps) {
  const usage = template.usage !== undefined
  const more = hasProfiles(template)
  const widths = usage && more ? dense : usage || more ? narrow : { ...narrow, ...wide }

  return (
    <TableHeader>
      <TableRow>
        <TableHead className={widths.name}>{name}</TableHead>
        <TableHead className={widths.source}>{source}</TableHead>
        <TableHead className={widths.detail}>{detail}</TableHead>
        {usage && (
          <>
            <TableHead className={widths.average}>Avg memory</TableHead>
            <TableHead className={widths.average}>Avg disk</TableHead>
          </>
        )}
        {profiles && <TableHead className={widths.profiles}>Profiles</TableHead>}
        <TableHead />
      </TableRow>
    </TableHeader>
  )
}
