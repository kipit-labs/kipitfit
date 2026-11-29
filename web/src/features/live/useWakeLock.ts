import { useEffect } from "react";

/**
 * Keeps the screen on while on is true. The browser drops the lock when the app goes to the background; it is taken
 * again when the app comes back. Without the Wake Lock API (older iOS), the screen sleeps as usual.
 */
export function useWakeLock(on: boolean) {
  useEffect(() => {
    if (!on || !("wakeLock" in navigator)) return;
    let lock: WakeLockSentinel | undefined;
    let done = false;
    const take = () => {
      if (document.visibilityState !== "visible") return;
      navigator.wakeLock.request("screen").then(
        (l) => (done ? void l.release().catch(() => {}) : (lock = l)),
        () => {}, // refused (low battery, no user gesture yet): the screen sleeps as usual
      );
    };
    take();
    document.addEventListener("visibilitychange", take);
    return () => {
      done = true;
      document.removeEventListener("visibilitychange", take);
      void lock?.release().catch(() => {});
    };
  }, [on]);
}
