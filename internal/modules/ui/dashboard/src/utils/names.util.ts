const list = new Intl.ListFormat("en")

/** andList is names as a sentence has them: "backend and frontend". */
export function andList(names: string[]) {
  return list.format(names)
}

/** counted is a number with its noun: "1 service", "4 services". */
export function counted(count: number, noun: string) {
  return `${String(count)} ${noun}${count === 1 ? "" : "s"}`
}
