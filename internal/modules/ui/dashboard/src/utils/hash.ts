/** hash is a number from a string: the same string always gives the same one, to pick a color for it by. */
export function hash(s: string) {
  let h = 0
  for (const ch of s) {
    h = (h * 31 + (ch.codePointAt(0) ?? 0)) >>> 0
  }

  return h
}
