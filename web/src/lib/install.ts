import { useSyncExternalStore } from "react";

/** Chrome's install prompt event, not in TypeScript's DOM types. */
type InstallPrompt = Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: "accepted" | "dismissed" }> };

/**
 * How the app can be installed here: already ("installed", so the card hides), with the browser's prompt
 * ("prompt": Chrome, Edge, Android), by hand on iPhone and iPad ("ios": Share › Add to Home Screen), or not at all.
 */
export type InstallState = "installed" | "prompt" | "ios" | "none";

let deferred: InstallPrompt | null = null;
let installed = matchMedia("(display-mode: standalone)").matches || (navigator as { standalone?: boolean }).standalone === true;
const listeners = new Set<() => void>();
const emit = () => listeners.forEach((l) => l());

// The browser fires it once, early: kept from the start for when the user taps Install.
window.addEventListener("beforeinstallprompt", (e) => {
  e.preventDefault();
  deferred = e as InstallPrompt;
  emit();
});
window.addEventListener("appinstalled", () => {
  installed = true;
  deferred = null;
  emit();
});

const ios = /iPad|iPhone|iPod/.test(navigator.userAgent);

const state = (): InstallState => (installed ? "installed" : deferred ? "prompt" : ios ? "ios" : "none");

export function useInstall() {
  return useSyncExternalStore((l) => {
    listeners.add(l);
    return () => listeners.delete(l);
  }, state);
}

/** Opens the browser's install prompt; the card goes once it's accepted. */
export async function install() {
  const e = deferred;
  if (!e) return;
  await e.prompt();
  if ((await e.userChoice).outcome === "accepted") installed = true;
  deferred = null;
  emit();
}
