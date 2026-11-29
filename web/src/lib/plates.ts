import type { Plates, Unit } from "./api";
import { useMe } from "./auth";
import { e1rm } from "./records";
import { gramsPerLb } from "./units";

const lb = (n: number) => Math.round(n * gramsPerLb);

/** The usual gym's bar and plates, when the user hasn't said what they own. */
export const standardPlates: Record<Unit, Plates> = {
  kg: { barG: 20000, platesG: [25000, 20000, 15000, 10000, 5000, 2500, 1250] },
  lb: { barG: lb(45), platesG: [45, 35, 25, 10, 5, 2.5].map(lb) },
};

/** The bar and plates the user owns, else the standard set of their unit. */
export function usePlates(): Plates {
  const me = useMe();
  return me.plates ?? standardPlates[me.unit];
}

/** The sizes the settings offer, heaviest first. */
export const plateSizes: Record<Unit, number[]> = {
  kg: [25000, 20000, 15000, 10000, 5000, 2500, 2000, 1250, 1000, 500],
  lb: [55, 45, 35, 25, 10, 5, 2.5, 1.25].map(lb),
};

/** lb sizes are rounded to the gram: a plate fits when within this of what's left. */
const slack = 5;

/** The plates on each side of the bar for target, heaviest first, and what they can't make; undefined under the bar. */
export function perSide(targetG: number, p: Plates): { plates: number[]; leftG: number } | undefined {
  if (targetG < p.barG - slack) return undefined;
  let rest = (targetG - p.barG) / 2;
  const plates: number[] = [];
  for (const g of p.platesG) {
    while (g <= rest + slack) {
      plates.push(g);
      rest -= g;
    }
  }
  const leftG = Math.round(rest * 2);
  return { plates, leftG: leftG > 2 * slack ? leftG : 0 };
}

/**
 * Warm-up sets up to a working weight: the bar for 10, then about 45 %, 70 % and 88 % for 5, 3 and 2, each rounded to
 * four of the smallest plate (5 kg, 10 lb) and dropped when it repeats a lighter one or reaches the work.
 */
export function ramp(workG: number, p: Plates): { weightG: number; reps: number }[] {
  if (workG <= p.barG) return [];
  const step = 4 * Math.min(...p.platesG);
  const out = [{ weightG: p.barG, reps: 10 }];
  for (const [pct, reps] of [
    [0.45, 5],
    [0.7, 3],
    [0.88, 2],
  ]) {
    const w = Math.round((workG * pct) / step) * step;
    if (w > out[out.length - 1].weightG && w < workG) out.push({ weightG: w, reps });
  }
  return out;
}

/** What weight × reps says you lift for 1 to 10 reps (Epley, the 1-rep row being the estimate); undefined past 12 reps. */
export function repMaxes(weightG: number, reps: number): { reps: number; weightG: number }[] | undefined {
  const max = e1rm(weightG, reps);
  if (max === undefined) return undefined;
  return Array.from({ length: 10 }, (_, i) => ({ reps: i + 1, weightG: i === 0 ? max : Math.round((max * 30) / (31 + i)) }));
}
