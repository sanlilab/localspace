/**
 * columns are the widths the template page's services and resources tables share, so their columns line up: the
 * name, where it comes from or who uses it, one detail (port or version), then the tags.
 */
export const columns = {
  name: "w-[24%]",
  source: "w-[32%]",
  detail: "w-[12%]",
} as const
