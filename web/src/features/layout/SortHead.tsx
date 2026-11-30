import { ArrowDown, ArrowUp, ArrowUpDown } from "lucide-react";
import { cn } from "cn";
import { TableHead } from "@kipit-labs/kipitidy/table";

import type { Sort, SortDir } from "@/lib/sort";

/**
 * A column head that sorts its table: a button, the order in `aria-sort`.
 * shortcut: lives in the app until kipitidy's Table has sortable heads; move it there when a second table needs one.
 */
export function SortHead<K extends string>({
  sort,
  column,
  first = "desc",
  onSort,
  className,
  children,
}: {
  sort: Sort<K>;
  column: K;
  /** The direction a first click sorts in. */
  first?: SortDir;
  onSort: (column: K, first: SortDir) => void;
  className?: string;
  children: React.ReactNode;
}) {
  const on = sort.key === column;
  const Icon = !on ? ArrowUpDown : sort.dir === "asc" ? ArrowUp : ArrowDown;
  return (
    <TableHead aria-sort={on ? (sort.dir === "asc" ? "ascending" : "descending") : undefined} className={className}>
      <button
        type="button"
        className={cn(
          "-mx-2 inline-flex items-center gap-1 rounded-md px-2 py-1 hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none",
          on && "text-foreground",
        )}
        onClick={() => onSort(column, first)}
      >
        {children}
        <Icon className={cn("size-3.5", !on && "opacity-50")} aria-hidden />
      </button>
    </TableHead>
  );
}
