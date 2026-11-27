import type { ITerminalOptions, ITheme } from "@xterm/xterm"
import { MinusIcon, PlusIcon, Settings2Icon } from "lucide-react"
import { useTheme } from "next-themes"
import { useMemo, useSyncExternalStore } from "react"

import { decode } from "@/api/decode"
import { Button } from "@/components/ui/button"
import { Label } from "@/components/ui/label"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
import { Switch } from "@/components/ui/switch"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"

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
const minFont = 10
const maxFont = 20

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

function update(patch: Partial<TerminalSettings>) {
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

/** Appearance is what a terminal takes from the settings: its xterm options and the background around it. */
export interface Appearance {
  options: ITerminalOptions
  background: string
}

/** useTerminalAppearance follows the settings, and the dashboard's theme when they say app. */
export function useTerminalAppearance(): Appearance {
  const settings = useSyncExternalStore(subscribe, () => current)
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

/** TerminalSettingsButton opens the settings every terminal shares: theme, font size and cursor. */
export function TerminalSettingsButton() {
  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button variant="ghost" size="icon-sm" aria-label="Terminal settings">
          <Settings2Icon />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-72">
        <TerminalFields />
      </PopoverContent>
    </Popover>
  )
}

/** TerminalFields are the terminal settings, in a terminal's popover and on the settings page alike. */
export function TerminalFields() {
  const settings = useSyncExternalStore(subscribe, () => current)

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <Label>Theme</Label>
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={settings.theme}
          onValueChange={(v) => {
            if (v === "app" || v === "dark" || v === "light") {
              update({ theme: v })
            }
          }}
        >
          <ToggleGroupItem value="dark">Dark</ToggleGroupItem>
          <ToggleGroupItem value="light">Light</ToggleGroupItem>
          <ToggleGroupItem value="app">Like the app</ToggleGroupItem>
        </ToggleGroup>
      </div>
      <div className="flex items-center justify-between">
        <Label>Font size</Label>
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="icon-xs"
            aria-label="Smaller"
            disabled={settings.fontSize <= minFont}
            onClick={() => {
              update({ fontSize: settings.fontSize - 1 })
            }}
          >
            <MinusIcon />
          </Button>
          <span className="w-6 text-center text-sm tabular-nums">{settings.fontSize}</span>
          <Button
            variant="outline"
            size="icon-xs"
            aria-label="Larger"
            disabled={settings.fontSize >= maxFont}
            onClick={() => {
              update({ fontSize: settings.fontSize + 1 })
            }}
          >
            <PlusIcon />
          </Button>
        </div>
      </div>
      <div className="flex flex-col gap-2">
        <Label>Cursor</Label>
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={settings.cursor}
          onValueChange={(v) => {
            if (v === "block" || v === "bar" || v === "underline") {
              update({ cursor: v })
            }
          }}
        >
          <ToggleGroupItem value="block">Block</ToggleGroupItem>
          <ToggleGroupItem value="bar">Bar</ToggleGroupItem>
          <ToggleGroupItem value="underline">Underline</ToggleGroupItem>
        </ToggleGroup>
      </div>
      <div className="flex items-center justify-between">
        <Label htmlFor="cursor-blink">Blinking cursor</Label>
        <Switch
          id="cursor-blink"
          checked={settings.cursorBlink}
          onCheckedChange={(v) => {
            update({ cursorBlink: v })
          }}
        />
      </div>
    </div>
  )
}
