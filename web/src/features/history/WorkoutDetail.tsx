import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ClipboardCopy, MoreHorizontal, Pencil, SearchX, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useParams } from "react-router";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@kipit-labs/kipitidy/dropdown-menu";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { Section } from "@kipit-labs/kipitidy/section";
import { CommentsPanel, KudosButton } from "@kipit-labs/social";

import { api, type LoggedWorkout, type Unit } from "@/lib/api";
import { useMe, useSignedIn } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { exerciseName } from "@/lib/exercises";
import { useLg } from "@/lib/media";
import { setLabels, setText } from "@/lib/sets";
import { formatWhen as when } from "@/lib/units";

import { ExerciseThumb } from "@/features/exercises/ExerciseMedia";
import { PageTitle } from "@/features/layout/Layout";
import { BackLink, Page } from "@/features/layout/Page";
import { RecordBadge, RecordLine, RecordMark } from "@/features/progress/RecordBadge";
import { useStartWorkout } from "@/features/workout/StartWorkout";
import { Facts } from "./History";

/** One past workout: its sets and records, to edit or delete. From lg, the records and comments beside the sets. */
export function WorkoutDetail() {
  const { t } = useTranslation();
  const { id = "" } = useParams();
  const { unit, id: myId } = useMe();
  const signedIn = useSignedIn();
  const lg = useLg();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [begin, startDialog] = useStartWorkout();
  const w = useQuery({ queryKey: ["workouts", id], queryFn: () => api.workout(id) });
  usePageTitle(w.isError ? "" : w.data?.title);
  const remove = useMutation({
    meta: { error: t("history.deleteFailed") },
    mutationFn: () => api.deleteWorkout(id),
    onSuccess: () => {
      navigate("/history", { replace: true });
      // Later workouts' records may change; this one is gone: don't fetch it again while its page leaves.
      void qc.invalidateQueries({ queryKey: ["workouts"], predicate: (q) => q.queryKey[1] !== id });
      void qc.invalidateQueries({ queryKey: ["progress"] });
      void qc.invalidateQueries({ queryKey: ["routines"] });
      void qc.invalidateQueries({ queryKey: ["programs"] });
      toast.success(t("history.deleted"));
    },
  });
  // A routine to train it again: your own workout, or one of a friend's you liked.
  const copy = useMutation({
    meta: { error: t("history.saveAsRoutineFailed") },
    mutationFn: () => api.routineFromWorkout(id),
    onSuccess: (r) => {
      void qc.invalidateQueries({ queryKey: ["routines"] });
      void qc.invalidateQueries({ queryKey: ["exercises"] });
      toast.success(t("history.routineSaved", { name: r.name }));
      navigate(`/routines/${r.id}`);
    },
  });
  if (w.isPending || w.isError)
    return (
      <Page title="" named parent={{ label: t("history.title"), link: <BackLink to="/history" /> }}>
        {w.isPending ? <Loading className="py-12" /> : <EmptyState icon={SearchX} title={errorMessage(w.error)} />}
      </Page>
    );
  const d = w.data;
  // Someone else's workout is read-only.
  const owner = d.owner;
  const notes = d.notes && <p className="text-sm whitespace-pre-line">{d.notes}</p>;
  const records = d.records.length > 0 && <Records workout={d} unit={unit} />;
  const exercises = <Exercises workout={d} unit={unit} signedIn={signedIn} />;
  const comments = <CommentsPanel path={`/api/workouts/${d.id}`} ownerId={owner?.id ?? myId} />;
  return (
    <Page
      title={d.title}
      named
      parent={owner ? { label: owner.name, link: <BackLink to={`/users/${owner.id}`} /> } : { label: t("history.title"), link: <BackLink to="/history" /> }}
    >
      <div className="space-y-4">
        <div>
          <PageTitle className="mb-1">{d.title}</PageTitle>
          <p className="text-sm text-muted-foreground">
            {owner && (
              <>
                <Link to={`/users/${owner.id}`} className="font-medium text-foreground underline-offset-4 hover:underline">
                  {owner.name}
                </Link>
                {"\u2003"}
              </>
            )}
            {when(d.startedAt)}
          </p>
          <Facts workout={d} unit={unit} />
          <div className="-ml-2 mt-2">
            <KudosButton path={`/api/workouts/${d.id}`} kudos={d.kudos} kudoed={d.kudoed} />
          </div>
        </div>
        {signedIn && (
          <div className="flex gap-2">
            {!owner && (
              <Button variant="outline" className="flex-1 lg:flex-none" onClick={() => begin(undefined, d)}>
                <Pencil data-icon="inline-start" />
                {t("history.edit")}
              </Button>
            )}
            <Button variant="outline" className="flex-1 lg:flex-none" loading={copy.isPending} onClick={() => copy.mutate()}>
              <ClipboardCopy data-icon="inline-start" />
              {t("history.saveAsRoutine")}
            </Button>
            {!owner && (
              <DropdownMenu modal={false}>
                <DropdownMenuTrigger asChild>
                  <Button variant="outline" size="icon" aria-label={t("history.menu", { title: d.title })} loading={remove.isPending}>
                    <MoreHorizontal />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <ConfirmDialog
                    trigger={
                      // Keeps the menu from closing (and unmounting the dialog) on select.
                      <DropdownMenuItem variant="destructive" onSelect={(e) => e.preventDefault()}>
                        <Trash2 />
                        {t("history.delete")}
                      </DropdownMenuItem>
                    }
                    title={t("history.deleteTitle", { title: d.title })}
                    description={t("history.deleteDescription")}
                    confirmLabel={t("history.deleteConfirm")}
                    cancelLabel={t("common.cancel")}
                    destructive
                    onConfirm={() => remove.mutate()}
                  />
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </div>
        )}
        {startDialog}
        {lg ? (
          <div className="grid grid-cols-[minmax(0,1fr)_20rem] items-start gap-6">
            <div className="min-w-0 space-y-4">
              {notes}
              {exercises}
            </div>
            <div className="space-y-4">
              {records}
              {comments}
            </div>
          </div>
        ) : (
          <>
            {notes}
            {exercises}
            {comments}
          </>
        )}
      </div>
    </Page>
  );
}

/** The records the workout beat, under the exercise each is of. */
function Records({ workout: d, unit }: { workout: LoggedWorkout; unit: Unit }) {
  const { t } = useTranslation();
  const groups = d.exercises.map((e, i) => ({ e, i, records: d.records.filter((r) => r.exercise === i) })).filter((g) => g.records.length > 0);
  return (
    <Section title={t("history.records", { count: d.records.length })}>
      <ul className="space-y-3" aria-label={t("history.records", { count: d.records.length })}>
        {groups.map(({ e, i, records }) => (
          <li key={i} className="space-y-1">
            <p className="truncate text-sm font-medium">{exerciseName(e.exercise)}</p>
            <div className="flex flex-wrap gap-1">
              {records.map((r) => (
                <RecordBadge key={r.kind} kind={r.kind} value={r.value} unit={unit} />
              ))}
            </div>
          </li>
        ))}
      </ul>
    </Section>
  );
}

/** Each exercise and its sets; someone else's custom exercises aren't ours to open, nor any for a guest. */
function Exercises({ workout: d, unit, signedIn }: { workout: LoggedWorkout; unit: Unit; signedIn: boolean }) {
  const { t } = useTranslation();
  const lg = useLg();
  const letters = { normal: "", warmup: t("sets.letters.warmup"), drop: t("sets.letters.drop"), failure: t("sets.letters.failure") };
  return d.exercises.map((e, i) => {
    const labels = setLabels(
      e.sets.map((s) => s.type),
      letters,
    );
    return (
      <Section key={i}>
        {e.exercise &&
          (d.owner && (e.exercise.custom || !signedIn) ? (
            <div className="flex items-center gap-3">
              <ExerciseThumb exercise={e.exercise} />
              <span className="min-w-0 flex-1 truncate font-medium">{exerciseName(e.exercise)}</span>
            </div>
          ) : (
            <Link to={`/exercises/${e.exerciseId}`} className="flex items-center gap-3 rounded-lg">
              <ExerciseThumb exercise={e.exercise} />
              <span className="min-w-0 flex-1 truncate font-medium">{exerciseName(e.exercise)}</span>
            </Link>
          ))}
        {e.notes && <p className="text-sm text-muted-foreground">{e.notes}</p>}
        {/* From lg they have a card of their own. */}
        {!lg && d.records.some((r) => r.exercise === i) && <RecordLine kinds={d.records.filter((r) => r.exercise === i).map((r) => r.kind)} />}
        <ol className="space-y-1 text-sm tabular-nums">
          {e.sets.map((s, j) => (
            <li key={j} className="flex gap-3">
              <span className="w-5 text-center text-muted-foreground">{labels[j]}</span>
              <span>{e.exercise ? setText(s, e.exercise.kind, unit, true) : ""}</span>
              {s.rpe != null && <span className="text-muted-foreground">@{s.rpe}</span>}
              {d.records.some((r) => r.exercise === i && r.set === j) && <RecordMark />}
            </li>
          ))}
        </ol>
      </Section>
    );
  });
}
