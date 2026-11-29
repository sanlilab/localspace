const units: [Intl.RelativeTimeFormatUnit, number][] = [
  ["day", 86_400],
  ["hour", 3_600],
  ["minute", 60],
  ["second", 1],
]

const relative = new Intl.RelativeTimeFormat("en", { numeric: "auto" })

/** formatSince writes how long ago a time was, such as "12 minutes ago". */
export function formatSince(at: string) {
  const seconds = Math.round((Date.parse(at) - Date.now()) / 1000)

  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size || unit === "second") {
      return relative.format(Math.round(seconds / size), unit)
    }
  }

  return ""
}

/** formatDuration writes a span between two times, such as "4m 12s". */
export function formatDuration(from: string, to: string) {
  let s = Math.max(0, Math.round((Date.parse(to) - Date.parse(from)) / 1000))
  const parts: string[] = []

  for (const [unit, size] of units) {
    if (s >= size || (unit === "second" && parts.length === 0)) {
      parts.push(`${String(Math.floor(s / size))}${unit[0]}`)
      s %= size
    }
  }

  return parts.slice(0, 2).join(" ")
}
