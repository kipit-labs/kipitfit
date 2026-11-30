export type SortDir = "asc" | "desc";
export type Sort<K extends string> = { key: K; dir: SortDir };

/** A copy of items in the order of one value each, numbers by size, text by the language's order; ties keep theirs. */
export function sortBy<T>(items: T[], value: (item: T) => number | string, dir: SortDir): T[] {
  const sign = dir === "asc" ? 1 : -1;
  return items
    .map((item, i) => ({ item, i, v: value(item) }))
    .sort((a, b) => sign * (typeof a.v === "string" ? a.v.localeCompare(String(b.v)) : a.v - Number(b.v)) || a.i - b.i)
    .map((x) => x.item);
}

/** The sort after a click on a column: the same one turns around, another starts with `first`. */
export const nextSort = <K extends string>(s: Sort<K>, key: K, first: SortDir): Sort<K> =>
  s.key === key ? { key, dir: s.dir === "asc" ? "desc" : "asc" } : { key, dir: first };
