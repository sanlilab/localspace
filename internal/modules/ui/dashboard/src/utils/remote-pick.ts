import type * as c from "@/types/api"

/** The pick that runs a service or resource on this machine, which a default remote would otherwise move. */
export const localWhere = "local"
/** The choice of a URL entered for the workspace, which needs no entry in the template. */
export const enteredWhere = "url"
/** remote:<name> is a remote the template lists, as a pick spells it. */
const remotePrefix = "remote:"
/** workspace:<name> is a workspace an external part is pinned to, as a pick spells it. */
const workspacePrefix = "workspace:"
/** The pick that sends an external part back to the order of its sources. */
export const autoWhere = "auto"

/** UnitChoice is where one service or resource runs in a form: here, on a remote of the template, or at a URL. */
export interface UnitChoice {
  /** where is localWhere, enteredWhere, or remote:<name>. */
  where: string
  /** url is the URL entered, for enteredWhere. */
  url: string
  /** attrs are the attributes the person typed, which replace the remote's own; the rest are left as they are. */
  attrs: Record<string, string>
}

/** remoteWhere is the choice of a remote of the template. */
export const remoteWhere = (name: string) => `${remotePrefix}${name}`

/** workspaceWhere is the choice of a workspace for an external part. */
export const workspaceWhere = (name: string) => `${workspacePrefix}${name}`

/** hasSources says an external part lists sources to choose among, which a part with one URL does not. */
export const hasSources = (e: c.TemplateExternal) => (e.sources?.length ?? 0) > 0

/** autoChoice leaves an external part to the order of its sources. */
export const autoChoice: UnitChoice = { where: autoWhere, url: "", attrs: {} }

/** currentExternalChoice is what a workspace set an external part to: auto, a workspace, a remote, or a URL. */
export function currentExternalChoice(part: c.RemoteUnit | undefined): UnitChoice {
  const pick = part?.pick ?? ""

  if (pick === "") {
    return autoChoice
  }

  return pick.startsWith(workspacePrefix) || pick.startsWith(remotePrefix)
    ? { where: pick, url: "", attrs: {} }
    : { where: enteredWhere, url: pick, attrs: {} }
}

/** remoteName is the template's remote a choice names, or undefined for another choice. */
export function remoteName(where: string) {
  return where.startsWith(remotePrefix) ? where.slice(remotePrefix.length) : undefined
}

/** templateChoice is where a unit runs when nothing is chosen: its default remote, else here. */
export function templateChoice(defaultRemote: string | undefined): UnitChoice {
  return { where: defaultRemote ? remoteWhere(defaultRemote) : localWhere, url: "", attrs: {} }
}

/** currentChoice is where a unit of a workspace runs now: here, on a remote of the template, or at a URL entered. */
export function currentChoice(remote: c.RemoteUnit | undefined): UnitChoice {
  if (remote === undefined) {
    return { where: localWhere, url: "", attrs: {} }
  }

  return remote.name
    ? { where: remoteWhere(remote.name), url: "", attrs: {} }
    : { where: enteredWhere, url: remote.url, attrs: {} }
}

/** isEnteredURL says text is something a person may enter for a remote: a URL with a scheme, or one secret that holds it. */
export function isEnteredURL(text: string) {
  return /^[A-Za-z][A-Za-z0-9+.-]*:\/\/\S+$/u.test(text) || /^\$\{secret:[^}]+\}$/u.test(text)
}

/** pickOf is what a choice sends as the unit's pick, or undefined when it leaves the unit where `from` has it. */
export function pickOf(choice: UnitChoice, from: UnitChoice): string | undefined {
  const url = choice.url.trim()

  switch (choice.where) {
    case localWhere:
      return from.where === localWhere ? undefined : localWhere
    case enteredWhere:
      return url !== "" && isEnteredURL(url) && !(from.where === enteredWhere && url === from.url) ? url : undefined
    default:
      return choice.where === from.where ? undefined : choice.where
  }
}

/** attrsOf are the attributes a choice sends for its remote: those the person typed; none for a unit that runs here. */
export function attrsOf(choice: UnitChoice): Record<string, string> | undefined {
  if (choice.where === localWhere) {
    return undefined
  }

  const typed = Object.entries(choice.attrs).filter(([, v]) => v.trim() !== "")

  return typed.length > 0 ? Object.fromEntries(typed.map(([k, v]) => [k, v.trim()])) : undefined
}

/**
 * remoteRequest gathers the picks and attributes of units' choices for a request, leaving out units that stay as
 * they are. A unit that runs here sends no attributes.
 */
export function remoteRequest(
  choices: Record<string, UnitChoice | undefined>,
  from: (unit: string) => UnitChoice
): { picks: Record<string, string>; attrs: Record<string, Record<string, string>> } {
  const picks: Record<string, string> = {}
  const attrs: Record<string, Record<string, string>> = {}

  for (const [unit, choice] of Object.entries(choices)) {
    if (choice === undefined) {
      continue
    }

    const pick = pickOf(choice, from(unit))
    if (pick !== undefined) {
      picks[unit] = pick
    }

    const typed = attrsOf(choice)
    if (typed !== undefined) {
      attrs[unit] = typed
    }
  }

  return { picks, attrs }
}

/** AttrRow is one attribute field of a remote: what the person typed or the remote's value, and whether it is missing. */
export interface AttrRow {
  name: string
  /** value is what the field holds: the typed text, else the remote's value when it can be edited as text. */
  value: string
  /** hint is shown when the field is empty: the remote's masked value, which cannot be edited. */
  hint: string
  /** missing marks an attribute the unit has when it runs here, and the remote does not give. */
  missing: boolean
  /** prefill is the remote's own value. */
  prefill: string | undefined
}

/**
 * attrRows are the attribute fields of a unit's chosen remote: the unit's own attributes and those its remote lists,
 * filled with the remote's values. A value hidden as a secret shows as a hint, not as text to edit.
 */
export function attrRows(choice: UnitChoice, declared: string[], given: Record<string, string> | undefined) {
  const names = [...new Set([...declared, ...Object.keys(given ?? {})])].toSorted((a, b) => a.localeCompare(b))

  return names.map((name): AttrRow => {
    const prefill = given?.[name]
    const masked = prefill?.includes(maskedText) === true
    const typed = name in choice.attrs ? choice.attrs[name] : undefined

    return {
      name,
      value: typed ?? (masked ? "" : (prefill ?? "")),
      hint: masked ? "unchanged: a secret" : "",
      missing: (typed ?? "").trim() === "" && prefill === undefined,
      prefill,
    }
  })
}

/** maskedText is what the server writes for a secret it hides. */
const maskedText = "********"
