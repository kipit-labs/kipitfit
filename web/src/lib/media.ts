import { useSyncExternalStore } from "react";

const lgQuery = "(min-width: 64rem)";

function subscribe(onChange: () => void) {
  const mql = matchMedia(lgQuery);
  mql.addEventListener("change", onChange);
  return () => mql.removeEventListener("change", onChange);
}

/** From Tailwind's `lg` (64rem): the desktop layouts, where a page shows side by side what a phone stacks or tabs. */
export const useLg = () => useSyncExternalStore(subscribe, () => matchMedia(lgQuery).matches);
