import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Download, FileUp, Plus, Search } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@kipit-labs/kipitidy/dropdown-menu";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Section } from "@kipit-labs/kipitidy/section";
import { Segmented, SegmentedItem } from "@kipit-labs/kipitidy/segmented";

import { api, type ExerciseSummary, type ImportPreview, type Unit } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";

import { ExercisePicker } from "@/features/exercises/ExercisePicker";
import { Back } from "@/features/history/History";
import { PageTitle } from "@/features/layout/Layout";
import { exerciseName } from "@/lib/exercises";

/** A name's pick: an exercise, or null for a new one. */
type Pick = ExerciseSummary | null;

/** Imports a Hevy or Strong CSV export: pick the file, check the matches, import. */
export function Import() {
  const { t } = useTranslation();
  const me = useMe();
  const [file, setFile] = useState<File>();
  const [unit, setUnit] = useState<Unit>(me.unit);
  const [picks, setPicks] = useState<Record<string, Pick>>({});
  const preview = useMutation({
    meta: { error: false },
    mutationFn: (f: File) => api.previewImport({ file: f, unit }),
    onSuccess: () => setPicks({}),
  });
  const choose = (f: File | undefined) => {
    setFile(f);
    preview.reset();
    if (f) preview.mutate(f);
  };
  return (
    <>
      <Back to="/me" label={t("nav.me")} />
      <PageTitle>{t("import.title")}</PageTitle>
      <div className="space-y-4">
        <Section title={t("import.importTitle")} description={t("import.intro")}>
          <label className="flex cursor-pointer items-center gap-3 rounded-xl border border-dashed p-4 transition-colors hover:bg-muted">
            <FileUp className="size-5 shrink-0 text-muted-foreground" aria-hidden />
            <span className="min-w-0 flex-1 truncate text-sm">{file?.name ?? t("import.pick")}</span>
            <input
              type="file"
              accept=".csv,text/csv"
              aria-label={t("import.file")}
              className="sr-only"
              onChange={(e) => choose(e.target.files?.[0])}
            />
          </label>
          {preview.isPending && <Loading className="py-6" />}
          {preview.isError && (
            <p role="alert" className="text-sm text-destructive">
              {errorMessage(preview.error)}
            </p>
          )}
        </Section>
        {file && preview.data && (
          <Review file={file} preview={preview.data} unit={unit} onUnit={setUnit} picks={picks} onPick={(name, p) => setPicks({ ...picks, [name]: p })} />
        )}
        <Export />
      </div>
    </>
  );
}

function Export() {
  const { t } = useTranslation();
  const tz = encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone);
  return (
    <Section title={t("import.export")} description={t("import.exportDescription")}>
      <div className="grid grid-cols-2 gap-2">
        <Button variant="outline" asChild>
          <a href={`/api/export.csv?tz=${tz}`} download>
            <Download data-icon="inline-start" />
            {t("import.exportCSV")}
          </a>
        </Button>
        <Button variant="outline" asChild>
          <a href="/api/export.json" download>
            <Download data-icon="inline-start" />
            {t("import.exportJSON")}
          </a>
        </Button>
      </div>
    </Section>
  );
}

function Review({
  file,
  preview,
  unit,
  onUnit,
  picks,
  onPick,
}: {
  file: File;
  preview: ImportPreview;
  unit: Unit;
  onUnit: (u: Unit) => void;
  picks: Record<string, Pick>;
  onPick: (name: string, p: Pick) => void;
}) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [changing, setChanging] = useState<string>();
  const run = useMutation({
    meta: { error: false },
    mutationFn: () =>
      api.runImport({ file, unit }, Object.fromEntries(Object.entries(picks).map(([name, p]) => [name, p?.id ?? ""]))),
    onSuccess: (res) => {
      toast.success(t("import.done", { count: res.imported }));
      void qc.invalidateQueries();
      void navigate("/history");
    },
  });
  const skipped = preview.workouts - preview.new;
  return (
    <>
      <Section title={t("import.found", { count: preview.workouts, source: preview.source === "hevy" ? "Hevy" : "Strong" })}>
        {skipped > 0 && <p className="text-sm text-muted-foreground">{t("import.skipped", { count: skipped })}</p>}
        {preview.source === "strong" && (
          <div className="flex items-center justify-between gap-3">
            <span className="text-sm font-medium" id="import-unit">
              {t("import.unit")}
            </span>
            <Segmented aria-labelledby="import-unit" value={unit} onValueChange={(v) => onUnit(v as Unit)}>
              <SegmentedItem value="kg">kg</SegmentedItem>
              <SegmentedItem value="lb">lb</SegmentedItem>
            </Segmented>
          </div>
        )}
      </Section>
      <Section title={t("import.exercises")} description={t("import.exercisesDescription")}>
        <ul className="divide-y">
          {preview.exercises.map((m) => {
            const pick = m.name in picks ? picks[m.name] : m.exercise;
            return (
              <li key={m.name} className="flex items-center gap-3 py-3" aria-label={m.name}>
                <div className="min-w-0 flex-1">
                  <p className="truncate font-medium">{m.name}</p>
                  <p className="truncate text-sm text-muted-foreground">
                    {pick ? t("import.as", { name: exerciseName(pick) }) : t("import.new", { kind: t(`exercises.kinds.${m.kind}`) })}
                    {" · "}
                    {t("import.sets", { count: m.sets })}
                  </p>
                </div>
                <DropdownMenu modal={false}>
                  <DropdownMenuTrigger asChild>
                    <Button variant="outline" size="sm" aria-label={t("import.change", { name: m.name })}>
                      {t("import.changeShort")}
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end" className="w-max">
                    <DropdownMenuItem onSelect={() => setChanging(m.name)}>
                      <Search />
                      {t("import.pickExercise")}
                    </DropdownMenuItem>
                    <DropdownMenuItem disabled={!pick} onSelect={() => onPick(m.name, null)}>
                      <Plus />
                      {t("import.useNew")}
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </li>
            );
          })}
        </ul>
      </Section>
      {run.isError && (
        <p role="alert" className="text-sm text-destructive">
          {errorMessage(run.error)}
        </p>
      )}
      <Button className="w-full" disabled={preview.new === 0} loading={run.isPending} onClick={() => run.mutate()}>
        {preview.new === 0 ? t("import.nothingNew") : t("import.run", { count: preview.new })}
      </Button>
      <ExercisePicker
        open={changing !== undefined}
        onOpenChange={(open) => !open && setChanging(undefined)}
        single
        onPick={([e]) => changing && e && onPick(changing, e)}
      />
    </>
  );
}
