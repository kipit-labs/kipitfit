import { cn } from "cn";

import type { Unit } from "@/lib/api";
import { formatWeight } from "@/lib/units";

/** How a plate looks, by its weight in grams: the competition colours, smaller plates shorter. lb sizes take the nearest. */
const looks: [from: number, look: string][] = [
  [24_000, "h-full bg-red-600 text-white"],
  [19_000, "h-full bg-blue-600 text-white"],
  [14_000, "h-[88%] bg-yellow-400 text-black"],
  [9_000, "h-[76%] bg-green-600 text-white"],
  [4_000, "h-[60%] bg-white text-black"],
  [2_200, "h-[48%] bg-neutral-700 text-white"],
  [0, "h-[40%] bg-neutral-400 text-black"],
];

/** One end of the bar with its plates, heaviest inside. Small, it is a drawing beside a text that says the same. */
export function Barbell({ plates, unit, label, small }: { plates: number[]; unit: Unit; label?: string; small?: boolean }) {
  return (
    <div aria-hidden={small} className={cn("flex items-center", small ? "h-7 w-18 shrink-0" : "h-28 w-full")}>
      <span className={cn("shrink-0 bg-neutral-400", small ? "h-0.5 w-2" : "h-2 w-8 rounded-l-full")} />
      <span className={cn("shrink-0 rounded-xs bg-neutral-500", small ? "h-2 w-0.5" : "h-7 w-2")} />
      <ul aria-label={label} className="flex h-full min-w-0 items-center gap-px">
        {plates.map((g, i) => (
          <li
            // A plate added slides on; those already there stay put.
            key={`${i}-${g}`}
            className={cn(
              "flex min-w-0 items-center justify-center overflow-hidden border border-black/20 font-semibold tabular-nums dark:border-white/20",
              looks.find(([from]) => g >= from)![1],
              small ? "w-1.5 rounded-xs" : "w-9 animate-in rounded-md text-xs duration-200 fade-in-0 slide-in-from-right-6",
            )}
          >
            {!small && formatWeight(g, unit)}
          </li>
        ))}
      </ul>
      <span className={cn("min-w-1 flex-1 bg-neutral-400", small ? "h-1" : "h-3.5 rounded-r-sm")} />
    </div>
  );
}
