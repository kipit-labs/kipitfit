import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarRange, Pencil, Plus, SearchX } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { Section } from "@kipit-labs/kipitidy/section";

import { api, type Program } from "@/lib/api";
import { errorMessage } from "@/lib/errors";
import { programsQuery } from "@/lib/programs";
import { routinesQuery } from "@/lib/routines";
import { useProgram } from "./useProgram";

/** The programs: the one followed with where it stands, and the others to start. */
export function Programs() {
  const { t } = useTranslation();
  const list = useQuery(programsQuery);
  const add = (
    <Button size="sm" variant="outline" asChild>
      <Link to="/programs/new">
        <Plus data-icon="inline-start" />
        {t("programs.new")}
      </Link>
    </Button>
  );
  return (
    <>
      <PageHeader
        title={t("programs.title")}
        // From md the sidebar has the way back.
        back={
          <Link to="/workout" className="md:hidden">
            {t("nav.workout")}
          </Link>
        }
        actions={add}
        className="mb-6 flex-row items-end justify-between"
      />
      {list.isPending ? (
        <Loading className="py-12" />
      ) : list.isError ? (
        <EmptyState icon={SearchX} title={errorMessage(list.error)} action={<Button onClick={() => list.refetch()}>{t("common.retry")}</Button>} />
      ) : list.data.length === 0 ? (
        <EmptyState icon={CalendarRange} title={t("programs.emptyTitle")} description={t("programs.emptyDescription")} />
      ) : (
        <ul className="space-y-3">
          {[...list.data].sort((a, b) => Number(!!b.startedAt) - Number(!!a.startedAt)).map((p) => (
            <li key={p.id}>
              <ProgramCard program={p} following={list.data.some((x) => x.startedAt)} />
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

function ProgramCard({ program: p, following }: { program: Program; following: boolean }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const routines = useQuery(routinesQuery).data?.routines;
  const followed = useProgram();
  const at = followed?.program.id === p.id ? followed : undefined;
  const save = useMutation({
    meta: { error: t("me.saveFailed") },
    mutationFn: (on: boolean) => (on ? api.startProgram(p.id) : api.stopProgram(p.id)),
    onSuccess: () => qc.invalidateQueries({ queryKey: programsQuery.queryKey }),
  });
  const start = (
    <Button size="sm" loading={save.isPending} disabled={p.days.length === 0} aria-label={t("programs.startNamed", { name: p.name })} onClick={following ? undefined : () => save.mutate(true)}>
      {t("programs.start")}
    </Button>
  );
  return (
    <Section
      title={p.name}
      description={`${t("programs.weeks", { count: p.weeks })}\u2003${p.days.map((d) => routines?.find((r) => r.id === d.routineId)?.name ?? "…").join(", ") || t("programs.noDays")}`}
    >
      {at?.next && <Standing done={at.next === "done" ? p.weeks * p.days.length : at.next.week * p.days.length + at.next.index} total={p.weeks * p.days.length} />}
      <div className="flex flex-wrap gap-2">
        {p.startedAt ? (
          <ConfirmDialog
            trigger={
              <Button size="sm" variant="outline" loading={save.isPending} aria-label={t("programs.stopNamed", { name: p.name })}>
                {t("programs.stop")}
              </Button>
            }
            title={t("programs.stopTitle", { name: p.name })}
            description={t("programs.stopDescription")}
            confirmLabel={t("programs.stop")}
            cancelLabel={t("common.cancel")}
            onConfirm={() => save.mutate(false)}
          />
        ) : following ? (
          <ConfirmDialog
            trigger={start}
            title={t("programs.replaceTitle", { name: p.name })}
            description={t("programs.replaceDescription")}
            confirmLabel={t("programs.start")}
            cancelLabel={t("common.cancel")}
            onConfirm={() => save.mutate(true)}
          />
        ) : (
          start
        )}
        <Button size="sm" variant="ghost" asChild>
          <Link to={`/programs/${p.id}`} aria-label={t("programs.editNamed", { name: p.name })}>
            <Pencil data-icon="inline-start" />
            {t("programs.editShort")}
          </Link>
        </Button>
      </div>
    </Section>
  );
}

function Standing({ done, total }: { done: number; total: number }) {
  const { t } = useTranslation();
  const label = t("programs.progress", { done, total });
  return (
    <div className="space-y-1.5">
      <p className="text-sm">{label}</p>
      <div role="progressbar" aria-label={label} aria-valuemin={0} aria-valuemax={total} aria-valuenow={done} className="h-1.5 overflow-hidden rounded-full bg-muted">
        <div className="h-full rounded-full bg-primary" style={{ width: `${(100 * done) / total}%` }} />
      </div>
    </div>
  );
}
