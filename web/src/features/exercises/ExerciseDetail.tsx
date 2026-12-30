import { useMutation, useQuery, useQueryClient, type UseQueryResult } from "@tanstack/react-query";
import { ChevronDown, ChevronLeft, Pencil, SearchX, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useLocation, useNavigate, useParams } from "react-router";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kipit-labs/kipitidy/collapsible";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { IconTile } from "@kipit-labs/kipitidy/icon-tile";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { Section } from "@kipit-labs/kipitidy/section";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kipit-labs/kipitidy/tabs";

import { api, type Exercise, type ExerciseSummary } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { useLg } from "@/lib/media";
import { equipmentIcon, exerciseName, exercisesQuery } from "@/lib/exercises";

import { ExerciseForm } from "./ExerciseForm";
import { ExerciseFrames } from "./ExerciseMedia";
import { History, HistoryTable, ProgressChart, Records } from "./ExerciseProgress";
import { chip } from "./Exercises";
import { StepSetting } from "./StepSetting";
import { PageTitle } from "@/features/layout/Layout";

export function ExerciseDetail() {
  const { t } = useTranslation();
  const { id = "" } = useParams();
  const qc = useQueryClient();
  const navigate = useNavigate();
  // Back keeps the list's search; a direct visit has no history to go back to.
  const first = useLocation().key === "default";
  const ex = useQuery({
    queryKey: ["exercises", id],
    queryFn: () => api.exercise(id),
    // The list row shows right away; instructions arrive with the full exercise.
    placeholderData: () => qc.getQueryData<ExerciseSummary[]>(exercisesQuery.queryKey)?.find((e) => e.id === id),
  });
  usePageTitle(ex.isError ? "" : ex.data && exerciseName(ex.data));
  return (
    <>
      <Button variant="ghost" size="sm" className="-ml-2 mb-2" onClick={() => (first ? navigate("/exercises", { replace: true }) : navigate(-1))}>
        <ChevronLeft data-icon="inline-start" />
        {t("exercises.back")}
      </Button>
      {ex.isPending ? (
        <Loading className="py-12" />
      ) : ex.isError ? (
        <EmptyState icon={SearchX} title={errorMessage(ex.error)} />
      ) : (
        <Details key={ex.data.id} exercise={ex.data} />
      )}
    </>
  );
}

function Details({ exercise: e }: { exercise: Exercise }) {
  const { t } = useTranslation();
  const { unit } = useMe();
  const [noFrames, setNoFrames] = useState(!e.media?.length);
  const progress = useQuery({ queryKey: ["progress", "exercise", e.id], queryFn: () => api.exerciseProgress(e.id) });
  const facts = [
    [t("exercises.fields.kind"), t(`exercises.kinds.${e.kind}`)],
    [t("exercises.fields.category"), t(`exercises.categories.${e.category}`)],
    [t("exercises.fields.equipment"), t(`exercises.equipment.${e.equipment}`)],
    ...(e.level ? [[t("exercises.fields.level"), t(`exercises.levels.${e.level}`)]] : []),
  ];
  const lg = useLg();
  const chart = progress.data && <ProgressChart kind={e.kind} sessions={progress.data.sessions} unit={unit} />;
  const about = (
    <Section>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-3">
        {facts.map(([label, value]) => (
          <div key={label}>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="text-sm font-medium">{value}</dd>
          </div>
        ))}
      </dl>
      <Muscles label={t("exercises.fields.primaryMuscles")} muscles={e.primaryMuscles} />
      {e.secondaryMuscles.length > 0 && <Muscles label={t("exercises.fields.secondaryMuscles")} muscles={e.secondaryMuscles} />}
    </Section>
  );
  const instructions = !!e.instructions?.length && (
    <Section>
      <Collapsible defaultOpen={lg}>
        <CollapsibleTrigger className="group flex w-full items-center justify-between rounded-md font-heading font-medium outline-none focus-visible:ring-3 focus-visible:ring-ring/50">
          {t("exercises.fields.instructions")}
          <ChevronDown className="size-4 text-muted-foreground transition-transform group-data-[state=open]:rotate-180" aria-hidden />
        </CollapsibleTrigger>
        <CollapsibleContent>
      <ol className="space-y-3 pt-4">
        {e.instructions.map((step, i) => (
          <li key={i} className="flex gap-3 text-sm">
            <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-muted text-xs font-medium">{i + 1}</span>
            <span className="pt-0.5">{step}</span>
          </li>
        ))}
      </ol>
        </CollapsibleContent>
      </Collapsible>
    </Section>
  );
  const frames = <ExerciseFrames exercise={e} onFail={() => setNoFrames(true)} />;
  return (
    <div className="space-y-4">
      {lg && frames}
      <div className="flex items-start gap-3">
        {(noFrames || !lg) && <IconTile icon={equipmentIcon(e.equipment)} className="mt-0.5" />}
        <div className="min-w-0 flex-1">
          <PageTitle className="mb-1">{exerciseName(e)}</PageTitle>
          {e.custom && <span className={`${chip} bg-primary/10 text-primary`}>{t("exercises.custom")}</span>}
        </div>
      </div>
      {e.custom && <Actions exercise={e} />}
      {lg ? (
        // From lg: the chart and records beside the details, the history below.
        <>
          <div className="grid grid-cols-[minmax(0,1fr)_22rem] items-start gap-6">
            <div className="min-w-0 space-y-4">
              {chart}
              <section aria-labelledby="exercise-records" className="space-y-3">
                <h2 id="exercise-records" className="font-heading text-lg font-semibold">
                  {t("exercises.tabs.records")}
                </h2>
                <Pending query={progress}>{(p) => <Records kind={e.kind} progress={p} unit={unit} />}</Pending>
              </section>
            </div>
            <div className="space-y-4">
              {about}
              <StepSetting exercise={e} />
              {instructions}
            </div>
          </div>
          <section aria-labelledby="exercise-history" className="space-y-3">
            <h2 id="exercise-history" className="font-heading text-lg font-semibold">
              {t("exercises.tabs.history")}
            </h2>
            <Pending query={progress}>{(p) => <HistoryTable kind={e.kind} sessions={p.sessions} unit={unit} />}</Pending>
          </section>
        </>
      ) : (
        <Tabs defaultValue="summary">
          <TabsList className="w-full">
            <TabsTrigger value="summary">{t("exercises.tabs.summary")}</TabsTrigger>
            <TabsTrigger value="records">{t("exercises.tabs.records")}</TabsTrigger>
            <TabsTrigger value="history">{t("exercises.tabs.history")}</TabsTrigger>
          </TabsList>
          <TabsContent value="summary" className="space-y-4">
            {chart}
            {about}
            {frames}
            {instructions}
            <StepSetting exercise={e} />
          </TabsContent>
          <TabsContent value="records">
            <Pending query={progress}>{(p) => <Records kind={e.kind} progress={p} unit={unit} />}</Pending>
          </TabsContent>
          <TabsContent value="history">
            <Pending query={progress}>{(p) => <History kind={e.kind} sessions={p.sessions} unit={unit} />}</Pending>
          </TabsContent>
        </Tabs>
      )}
    </div>
  );
}

function Pending<T>({ query, children }: { query: UseQueryResult<T>; children: (data: T) => React.ReactNode }) {
  if (query.isPending) return <Loading className="py-12" />;
  if (query.isError) return <EmptyState icon={SearchX} title={errorMessage(query.error)} />;
  return children(query.data);
}

function Muscles({ label, muscles }: { label: string; muscles: string[] }) {
  const { t } = useTranslation();
  return (
    <div className="space-y-1.5">
      <p className="text-xs text-muted-foreground">{label}</p>
      <div className="flex flex-wrap gap-1">
        {muscles.map((m) => (
          <span key={m} className={chip}>
            {t(`exercises.muscles.${m}`)}
          </span>
        ))}
      </div>
    </div>
  );
}

function Actions({ exercise: e }: { exercise: Exercise }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const remove = useMutation({
    meta: { error: t("exercises.deleteFailed") },
    mutationFn: () => api.deleteExercise(e.id),
    onSuccess: () => {
      navigate("/exercises", { replace: true });
      qc.removeQueries({ queryKey: ["exercises", e.id] });
      void qc.invalidateQueries({ queryKey: ["exercises"], exact: true });
      toast.success(t("exercises.deleted"));
    },
  });
  return (
    <div className="grid grid-cols-2 gap-2">
      <ExerciseForm
        exercise={e}
        trigger={
          <Button variant="outline">
            <Pencil data-icon="inline-start" />
            {t("exercises.edit")}
          </Button>
        }
      />
      <ConfirmDialog
        trigger={
          <Button variant="outline" loading={remove.isPending}>
            <Trash2 data-icon="inline-start" />
            {t("exercises.delete")}
          </Button>
        }
        title={t("exercises.deleteTitle", { name: exerciseName(e) })}
        description={t("exercises.deleteDescription")}
        confirmLabel={t("exercises.deleteConfirm")}
        cancelLabel={t("common.cancel")}
        destructive
        onConfirm={() => remove.mutate()}
      />
    </div>
  );
}
