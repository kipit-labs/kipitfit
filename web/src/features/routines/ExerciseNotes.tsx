import { NotebookPen } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { DropdownMenuItem } from "@kipit-labs/kipitidy/dropdown-menu";
import { Input } from "@kipit-labs/kipitidy/input";

/**
 * An exercise's notes: a field once there are some, else an item of its menu that opens it. `menu` goes on the menu's
 * content, so closing it leaves the focus in the field.
 */
export function useExerciseNotes(notes: string, onChange: (notes: string) => void) {
  const { t } = useTranslation();
  const [shown, setShown] = useState(!!notes);
  const opening = useRef(false);
  const input = useRef<HTMLInputElement>(null);
  return {
    item: !shown && (
      <DropdownMenuItem
        onSelect={() => {
          opening.current = true;
          setShown(true);
        }}
      >
        <NotebookPen />
        {t("routines.addNote")}
      </DropdownMenuItem>
    ),
    menu: {
      onCloseAutoFocus: (e: Event) => {
        if (!opening.current) return;
        opening.current = false;
        e.preventDefault();
        input.current?.focus();
      },
    },
    field: shown && (
      <Input
        ref={input}
        className="mt-2"
        placeholder={t("routines.exerciseNotes")}
        aria-label={t("routines.exerciseNotes")}
        maxLength={1000}
        value={notes}
        onChange={(e) => onChange(e.target.value)}
      />
    ),
  };
}
