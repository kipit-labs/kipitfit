import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, ChevronLeft, ClipboardList, Plus, SearchX, Trash2, X } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useParams } from "react-router";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { Loading } from "@kipit-labs/kipitidy/loading";

import { api, type Program, type Routine } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { programsQuery } from "@/lib/programs";
import { move, routinesQuery } from "@/lib/routines";

// As internal/domain/program.go.
const maxWeeks = 52;
const maxDays = 14;

/** Creates a program (/programs/new) or edits one (/programs/:id). */
export function ProgramEditor() {
  const { t } = useTranslation();
  const { id } = useParams();
  const list = useQuery(programsQuery);
  const routines = useQuery(routinesQuery);
  const error = list.error ?? routines.error;
  if (error) return <EmptyState icon={SearchX} title={errorMessage(error)} />;
  if (!list.data || !routines.data) return <Loading className="py-12" />;
  const program = id ? list.data.find((p) => p.id === id) : undefined;
  if (id && !program) return <EmptyState icon={SearchX} title={t("errors.not_found")} />;
  if (!routines.data.routines.length)
    return (
      <EmptyState
        icon={ClipboardList}
        title={t("programs.needsRoutine")}
        action={
          <Button asChild>
            <Link to="/routines/new">{t("routines.new")}</Link>
          </Button>
        }
      />
    );
  return <Editor key={id ?? "new"} program={program} routines={routines.data.routines} />;
}

function Editor({ program, routines }: { program?: Program; routines: Routine[] }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [name, setName] = useState(program?.name ?? "");
  const [weeks, setWeeks] = useState(String(program?.weeks ?? 8));
  const [days, setDays] = useState(() => program?.days.map((d) => d.routineId) ?? [routines[0].id]);
  const back = () => navigate("/programs");
  const done = () => {
    void qc.invalidateQueries({ queryKey: programsQuery.queryKey });
    back();
  };
  const save = useMutation({
    meta: { error: t("programs.saveFailed") },
    mutationFn: () => {
      const body = { name, weeks: Number(weeks), routines: days };
      return program ? api.updateProgram(program.id, body) : api.createProgram(body);
    },
    onSuccess: done,
  });
  const remove = useMutation({
    meta: { error: t("programs.deleteFailed") },
    mutationFn: () => api.deleteProgram(program!.id),
    onSuccess: () => {
      toast.success(t("programs.deleted"));
      done();
    },
  });
  return (
    <>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <div className="sticky top-0 z-10 -mx-4 mb-4 flex items-center justify-between gap-2 bg-background/95 px-4 py-2 backdrop-blur">
          <Button type="button" variant="ghost" size="sm" className="-ml-2" onClick={back}>
            <ChevronLeft data-icon="inline-start" />
            {t("common.cancel")}
          </Button>
          <h1 className="truncate font-heading font-semibold">{t(program ? "programs.edit" : "programs.new")}</h1>
          <Button type="submit" size="sm" loading={save.isPending} disabled={days.length === 0}>
            {t("common.save")}
          </Button>
        </div>
        <div className="lg:grid lg:grid-cols-[18rem_minmax(0,1fr)] lg:items-start lg:gap-8">
          <div className="space-y-3 lg:sticky lg:top-16">
            <FloatingInput label={t("programs.name")} required maxLength={100} autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} />
            <FloatingInput label={t("programs.weeksLabel")} required type="number" inputMode="numeric" min={1} max={maxWeeks} value={weeks} onChange={(e) => setWeeks(e.target.value)} />
            <p className="text-sm text-muted-foreground">{t("programs.help")}</p>
          </div>
          <section aria-labelledby="program-days" className="mt-6 min-w-0 lg:mt-0">
            <h2 id="program-days" className="mb-3 font-heading text-lg font-semibold">
              {t("programs.week")}
            </h2>
            <ol className="space-y-2">
              {days.map((routineId, i) => (
                <li key={i} className="flex items-center gap-1">
                  <FloatingSelect
                    className="min-w-0 flex-1"
                    label={t("programs.workout", { n: i + 1 })}
                    value={routineId}
                    onValueChange={(v) => setDays(days.map((d, j) => (j === i ? v : d)))}
                    options={routines.map((r) => ({ value: r.id, label: r.name }))}
                  />
                  <Button type="button" variant="ghost" size="icon-sm" disabled={i === 0} aria-label={t("programs.moveUp", { n: i + 1 })} onClick={() => setDays(move(days, i, -1))}>
                    <ArrowUp />
                  </Button>
                  <Button type="button" variant="ghost" size="icon-sm" disabled={i === days.length - 1} aria-label={t("programs.moveDown", { n: i + 1 })} onClick={() => setDays(move(days, i, 1))}>
                    <ArrowDown />
                  </Button>
                  <Button type="button" variant="ghost" size="icon-sm" aria-label={t("programs.removeWorkout", { n: i + 1 })} onClick={() => setDays(days.filter((_, j) => j !== i))}>
                    <X />
                  </Button>
                </li>
              ))}
            </ol>
            <Button
              type="button"
              variant="outline"
              size="lg"
              className="mt-3 w-full"
              disabled={days.length >= maxDays}
              // The routine after the last one: a split in the list's order takes one tap a day.
              onClick={() => setDays([...days, routines[(routines.findIndex((r) => r.id === days.at(-1)) + 1) % routines.length].id])}
            >
              <Plus data-icon="inline-start" />
              {t("programs.addWorkout")}
            </Button>
          </section>
        </div>
      </form>
      {program && (
        <ConfirmDialog
          trigger={
            <Button type="button" variant="ghost" className="mt-6 w-full text-destructive lg:ml-auto lg:flex lg:w-auto" loading={remove.isPending}>
              <Trash2 data-icon="inline-start" />
              {t("programs.delete")}
            </Button>
          }
          title={t("programs.deleteTitle", { name: program.name })}
          description={t("programs.deleteDescription")}
          confirmLabel={t("programs.deleteConfirm")}
          cancelLabel={t("common.cancel")}
          destructive
          onConfirm={() => remove.mutate()}
        />
      )}
    </>
  );
}
