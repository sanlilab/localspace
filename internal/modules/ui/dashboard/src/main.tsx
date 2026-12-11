import "@/lib/zod.config"
import { createRoot } from "react-dom/client"

import "./index.css"
import { AppProvider } from "@/app/provider"
import { AppRouter } from "@/app/router"
import { loadPreload } from "@/lib/preload"
import { startSession } from "@/lib/session"
import { applyTextSize } from "@/stores/display-settings"

// The chosen text size applies before the first render, so the page never draws at another size first.
applyTextSize()

const root = document.querySelector("#root")
if (root === null) {
  throw new Error("index.html has no #root")
}

try {
  await startSession()
} catch {
  // A failed session start leaves the page signed out, which tells the user to run lo ui.
}

await loadPreload()

createRoot(root).render(
  <AppProvider>
    <AppRouter />
  </AppProvider>
)
