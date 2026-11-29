import { useQuery } from "@tanstack/react-query";

import { api, type MeasureKind, type Unit } from "./api";
import { formatNumber, gramsPerLb, parseNumber } from "./units";

export const measureKinds: MeasureKind[] = [
  "weight",
  "body_fat",
  "neck",
  "chest",
  "waist",
  "hips",
  "arm_l",
  "arm_r",
  "thigh_l",
  "thigh_r",
  "calf_l",
  "calf_r",
];

/** What a kind shows in: weight in the account's unit, lengths in cm, or inches for lb accounts. */
export function measureUnit(kind: MeasureKind, unit: Unit): string {
  if (kind === "weight") return unit;
  if (kind === "body_fat") return "%";
  return unit === "lb" ? "in" : "cm";
}

/** How many stored units (g, tenths of a percent, mm) one shown unit is. */
function scale(kind: MeasureKind, unit: Unit): number {
  if (kind === "weight") return unit === "lb" ? gramsPerLb : 1000;
  if (kind === "body_fat") return 10;
  return unit === "lb" ? 25.4 : 10;
}

/** A value typed in the kind's unit, stored; null when blank, undefined when not a number ≥ 0. */
export function parseMeasure(kind: MeasureKind, text: string, unit: Unit): number | null | undefined {
  const n = parseNumber(text);
  return n == null ? n : Math.round(n * scale(kind, unit));
}

/** A stored value as a number in the kind's unit, to a tenth. */
export const measureIn = (kind: MeasureKind, value: number, unit: Unit) => Math.round((value / scale(kind, unit)) * 10) / 10;

/** A stored value shown in the kind's unit, to a tenth. */
export const formatMeasure = (kind: MeasureKind, value: number, unit: Unit) => formatNumber(measureIn(kind, value, unit), { maximumFractionDigits: 1 });

export const measurementsQuery = { queryKey: ["measurements"], queryFn: api.measurements } as const;

/** The latest weigh-in in grams, undefined before the first (or offline). */
export function useBodyweight(): number | undefined {
  const weights = useQuery(measurementsQuery).data?.filter((m) => m.kind === "weight");
  return weights?.[weights.length - 1]?.value;
}
