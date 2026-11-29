/**
 * columns are the widths the template page's services and resources tables share, so their columns line up: the
 * name, where it comes from or who uses it, one detail (port or version), then the tags. With recorded usage the source
 * makes room for the averages' columns.
 */
export const columns = {
  name: "w-[24%]",
  source: "w-[32%]",
  sourceWithUsage: "w-[22%]",
  detail: "w-[12%]",
  average: "w-[10%]",
} as const
