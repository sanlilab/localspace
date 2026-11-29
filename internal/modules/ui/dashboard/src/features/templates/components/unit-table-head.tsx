import { TableHead, TableHeader, TableRow } from "@/components/ui/table"

/**
 * columns are the widths the template page's services and resources tables share, so their columns line up. With
 * recorded usage the source makes room for the averages' columns.
 */
const columns = {
  name: "w-[24%]",
  source: "w-[32%]",
  sourceWithUsage: "w-[22%]",
  detail: "w-[12%]",
  average: "w-[10%]",
} as const

/**
 * UnitTableHead is the head of the template page's services and resources tables: the name, the source (or who uses
 * it) and one detail, then the averages' columns when the template has recorded usage, and the tags.
 */
export function UnitTableHead({
  name,
  source,
  detail,
  usage,
}: {
  name: string
  source: string
  detail: string
  usage: boolean
}) {
  return (
    <TableHeader>
      <TableRow>
        <TableHead className={columns.name}>{name}</TableHead>
        <TableHead className={usage ? columns.sourceWithUsage : columns.source}>{source}</TableHead>
        <TableHead className={columns.detail}>{detail}</TableHead>
        {usage && (
          <>
            <TableHead className={columns.average}>Avg memory</TableHead>
            <TableHead className={columns.average}>Avg disk</TableHead>
          </>
        )}
        <TableHead />
      </TableRow>
    </TableHeader>
  )
}
