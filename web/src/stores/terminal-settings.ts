import type { ITerminalOptions, ITheme } from "@xterm/xterm"
import { useTheme } from "next-themes"
import { useMemo, useSyncExternalStore } from "react"

import { decode } from "@/lib/decode"

/** TerminalSettings are how every terminal of the dashboard looks, logs and shells alike; this browser keeps them. */
export interface TerminalSettings {
  /** theme is dark, light, or app to follow the dashboard's theme. */
  theme: "app" | "dark" | "light"
  fontSize: number
  cursor: "block" | "bar" | "underline"
  cursorBlink: boolean
}

const key = "lo.terminal"
const defaults: TerminalSettings = { theme: "dark", fontSize: 12, cursor: "block", cursorBlink: true }
export const minFont = 10
export const maxFont = 20

const dark: ITheme = {
  background: "#09090b",
  foreground: "#e4e4e7",
  cursor: "#e4e4e7",
  cursorAccent: "#09090b",
  selectionBackground: "#3f3f46",
}

// A light background washes out the usual ANSI yellow, white and cyan; these keep every color readable.
const light: ITheme = {
  background: "#ffffff",
  foreground: "#18181b",
  cursor: "#18181b",
  cursorAccent: "#ffffff",
  selectionBackground: "#d4d4d8",
  black: "#18181b",
  red: "#b91c1c",
  green: "#15803d",
  yellow: "#a16207",
  blue: "#1d4ed8",
  magenta: "#a21caf",
  cyan: "#0e7490",
  white: "#52525b",
  brightBlack: "#71717a",
  brightRed: "#dc2626",
  brightGreen: "#16a34a",
  brightYellow: "#ca8a04",
  brightBlue: "#2563eb",
  brightMagenta: "#c026d3",
  brightCyan: "#0891b2",
  brightWhite: "#27272a",
}

const listeners = new Set<() => void>()
let current = read()

/** read takes the stored settings, keeping each field only when it is valid. */
function read(): TerminalSettings {
  let stored: Partial<Record<keyof TerminalSettings, unknown>> = {}
  try {
    const raw = localStorage.getItem(key)
    if (raw !== null) {
      stored = decode<typeof stored>(raw)
    }
  } catch {
    // Settings that do not parse are dropped for the defaults.
  }

  const { theme, fontSize, cursor, cursorBlink } = stored

  return {
    theme: theme === "app" || theme === "light" || theme === "dark" ? theme : defaults.theme,
    fontSize: typeof fontSize === "number" && fontSize >= minFont && fontSize <= maxFont ? fontSize : defaults.fontSize,
    cursor: cursor === "bar" || cursor === "underline" || cursor === "block" ? cursor : defaults.cursor,
    cursorBlink: typeof cursorBlink === "boolean" ? cursorBlink : defaults.cursorBlink,
  }
}

/** updateTerminalSettings keeps a change in this browser; every terminal applies it. */
export function updateTerminalSettings(patch: Partial<TerminalSettings>) {
  current = { ...current, ...patch }
  localStorage.setItem(key, JSON.stringify(current))
  for (const l of listeners) {
    l()
  }
}

function subscribe(listener: () => void) {
  listeners.add(listener)

  return () => {
    listeners.delete(listener)
  }
}

/** useTerminalSettings is the settings as they are now, following changes. */
export function useTerminalSettings() {
  return useSyncExternalStore(subscribe, () => current)
}

/** Appearance is what a terminal takes from the settings: its xterm options and the background around it. */
export interface Appearance {
  options: ITerminalOptions
  background: string
}

/** useTerminalAppearance follows the settings, and the dashboard's theme when they say app. */
export function useTerminalAppearance(): Appearance {
  const settings = useTerminalSettings()
  const { resolvedTheme } = useTheme()
  const isLight = settings.theme === "light" || (settings.theme === "app" && resolvedTheme === "light")

  // One object per change, so terminals apply it only when something changed.
  return useMemo(() => {
    const theme = isLight ? light : dark

    return {
      options: { theme, fontSize: settings.fontSize, cursorStyle: settings.cursor, cursorBlink: settings.cursorBlink },
      background: theme.background ?? "",
    }
  }, [settings, isLight])
}
