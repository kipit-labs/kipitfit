import { useRef, useState } from "react";
import { cn } from "cn";
import { Input } from "@kipit-labs/kipitidy/input";

/**
 * A set-table field. It keeps what is typed ("92." on the way to "92.5") and
 * reports each value that parses; one that doesn't is marked invalid.
 */
export function CellInput<T>({
  value,
  parse,
  onValue,
  className,
  ...props
}: Omit<React.ComponentProps<"input">, "value" | "onChange"> & {
  /** The value as text, read once when the field mounts. */
  value: string;
  parse: (text: string) => T | undefined;
  onValue: (v: T) => void;
}) {
  const [text, setText] = useState(value);
  const bad = parse(text) === undefined;
  const entered = useRef(false);
  return (
    <Input
      autoComplete="off"
      aria-invalid={bad || undefined}
      className={cn("h-11 px-1 md:h-8 text-center tabular-nums", className)}
      value={text}
      // Typing replaces the value, no backspaces between sets; a typo stays, to correct.
      onFocus={(e) => {
        entered.current = true;
        if (!bad) e.currentTarget.select();
      }}
      // Safari puts the caret where the tap was once the click is over: the tap that enters the field selects again,
      // unless a digit was typed meanwhile.
      onClick={(e) => {
        const field = e.currentTarget;
        const before = field.value;
        if (entered.current && !bad) requestAnimationFrame(() => field.value === before && field.select());
        entered.current = false;
      }}
      onChange={(e) => {
        setText(e.target.value);
        const v = parse(e.target.value);
        if (v !== undefined) onValue(v);
      }}
      {...props}
    />
  );
}
