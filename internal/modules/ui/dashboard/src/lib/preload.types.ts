/** Preload is the first data of a page, as GET /api/preload answers it (internal/modules/ui/preload.go). */
export interface Preload {
  /** seq is the newest event before the data was read: events up to it are already in the data. */
  seq: number
  queries: { key: string[]; data: unknown }[]
}
