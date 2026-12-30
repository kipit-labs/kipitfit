import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Ruler, SearchX, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { enUS, fr } from "react-day-picker/locale";
import { Link } from "react-router";
import { CartesianGrid, Line, LineChart, XAxis, YAxis } from "recharts";
import { Button } from "@kipit-labs/kipitidy/button";
import { ChartContainer, ChartTooltip, ChartTooltipContent } from "@kipit-labs/kipitidy/chart";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { DateField } from "@kipit-labs/kipitidy/date-field";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { Section } from "@kipit-labs/kipitidy/section";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kipit-labs/kipitidy/table";

import { api, type MeasureKind, type Measurement, type Unit } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { useLg } from "@/lib/media";
import { formatMeasure, measureIn, measureKinds, measurementsQuery, measureUnit, parseMeasure } from "@/lib/measurements";
import { formatNumber } from "@/lib/units";
import { currentLanguage } from "@/i18n";

const shortDate = (iso: string | number) => new Date(iso).toLocaleDateString(currentLanguage(), { day: "numeric", month: "short" });
const longDate = (iso: string | number) => new Date(iso).toLocaleDateString(currentLanguage(), { dateStyle: "medium" });
/** From one value to another, signed: "−0.4". */
const changeText = (kind: MeasureKind, from: Measurement, to: Measurement, unit: Unit) =>
  formatNumber(measureIn(kind, to.value, unit) - measureIn(kind, from.value, unit), { maximumFractionDigits: 1, signDisplay: "exceptZero" });
/** Today as the date field wants it, in local time. */
const today = () => new Date(Date.now() - new Date().getTimezoneOffset() * 60_000).toISOString().slice(0, 10);

/** The app's dates, with weeks from Monday as on the training calendar. */
const calendarLocale = () => (currentLanguage() === "fr" ? fr : { ...enUS, options: { ...enUS.options, weekStartsOn: 1 as const } });

/** Body measurements: pick what, add a value, see it over time. */
export function Measurements() {
  const { t } = useTranslation();
  const { unit } = useMe();
  const [kind, setKind] = useState<MeasureKind>("weight");
  const list = useQuery(measurementsQuery);
  const values = list.data?.filter((m) => m.kind === kind) ?? [];
  return (
    <>
      <PageHeader
        title={t("body.title")}
        back={
          <Link to="/progress" className="md:hidden">
            {t("nav.stats")}
          </Link>
        }
        className="mb-6"
      />
      {/* From lg the chart and the history take the page, what to log sits on the right. */}
      {/* On phones one column: what, how it goes, then the form and the history (`contents` lets `order` mix the two). */}
      <div className="flex flex-col gap-4 lg:grid lg:grid-cols-[minmax(0,1fr)_20rem] lg:items-start lg:gap-6">
        <div className="contents lg:sticky lg:top-6 lg:order-2 lg:block lg:space-y-4">
          <FloatingSelect
            label={t("body.kind")}
            value={kind}
            onValueChange={(v) => setKind(v as MeasureKind)}
            options={measureKinds.map((k) => ({ value: k, label: t(`body.kinds.${k}`) }))}
          />
          <div className="order-2">
            <AddForm kind={kind} unit={unit} />
          </div>
        </div>
        <div className="contents min-w-0 lg:block lg:space-y-4">
          {list.isPending ? (
            <Loading className="order-3 py-12" />
          ) : list.isError ? (
            <EmptyState
              icon={SearchX}
              title={errorMessage(list.error)}
              action={<Button onClick={() => list.refetch()}>{t("common.retry")}</Button>}
            />
          ) : values.length === 0 ? (
            <EmptyState icon={Ruler} title={t("body.emptyTitle")} description={t("body.emptyDescription")} className="order-3" />
          ) : (
            <>
              {values.length > 1 && (
                <div className="order-1">
                  <Chart kind={kind} values={values} unit={unit} />
                </div>
              )}
              <div className="order-3">
                <History kind={kind} values={values} unit={unit} />
              </div>
            </>
          )}
        </div>
      </div>
    </>
  );
}

function AddForm({ kind, unit }: { kind: MeasureKind; unit: Unit }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [text, setText] = useState("");
  const [date, setDate] = useState(today);
  const [invalid, setInvalid] = useState(false);
  const add = useMutation({
    meta: { error: false },
    mutationFn: (value: number) => api.addMeasurement({ kind, value, measuredAt: new Date(`${date}T12:00`).toISOString() }),
    onSuccess: () => {
      setText("");
      void qc.invalidateQueries({ queryKey: ["measurements"] });
    },
  });
  return (
    <Section title={t("body.add")}>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          const value = parseMeasure(kind, text, unit);
          setInvalid(!value);
          if (value) add.mutate(value);
        }}
      >
        <div className="grid grid-cols-2 gap-2">
          <FloatingInput
            label={t("body.value", { unit: measureUnit(kind, unit) })}
            inputMode="decimal"
            required
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
          <DateField label={t("body.date")} locale={calendarLocale()} value={date} onChange={setDate} />
        </div>
        {(invalid || add.error) && (
          <p role="alert" className="text-sm text-destructive">
            {invalid ? t("body.invalid") : errorMessage(add.error)}
          </p>
        )}
        <Button type="submit" className="w-full" loading={add.isPending}>
          {t("body.save")}
        </Button>
      </form>
    </Section>
  );
}

function Chart({ kind, values, unit }: { kind: MeasureKind; values: Measurement[]; unit: Unit }) {
  const { t } = useTranslation();
  const u = measureUnit(kind, unit);
  const data = values.map((m) => ({ date: Date.parse(m.measuredAt), raw: m.value, value: measureIn(kind, m.value, unit) }));
  const [first, last] = [values[0], values[values.length - 1]];
  return (
    <Section
      title={`${formatMeasure(kind, last.value, unit)} ${u}`}
      description={t("body.since", { change: `${changeText(kind, first, last, unit)} ${u}`, date: shortDate(first.measuredAt) })}
    >
      <ChartContainer
        config={{ value: { label: t(`body.kinds.${kind}`), color: "var(--primary)" } }}
        className="aspect-auto h-48 w-full lg:h-80"
        role="img"
        aria-label={t("body.chart", { kind: t(`body.kinds.${kind}`) })}
      >
        <LineChart data={data} margin={{ top: 8, right: 8, left: 0, bottom: 0 }}>
          <CartesianGrid vertical={false} />
          <XAxis dataKey="date" type="number" scale="time" domain={["dataMin", "dataMax"]} tickFormatter={shortDate} tickLine={false} axisLine={false} minTickGap={24} />
          <YAxis width={44} tickLine={false} axisLine={false} domain={["auto", "auto"]} />
          <ChartTooltip
            content={
              <ChartTooltipContent
                labelFormatter={(_, p) => longDate(p[0]?.payload.date)}
                formatter={(_v, _n, item) => (
                  <span className="font-medium tabular-nums">
                    {formatMeasure(kind, item.payload.raw, unit)} {u}
                  </span>
                )}
              />
            }
          />
          <Line dataKey="value" type="monotone" stroke="var(--color-value)" strokeWidth={2} dot={{ r: 3 }} isAnimationActive={false} />
        </LineChart>
      </ChartContainer>
    </Section>
  );
}

function History({ kind, values, unit }: { kind: MeasureKind; values: Measurement[]; unit: Unit }) {
  const { t } = useTranslation();
  const lg = useLg();
  const qc = useQueryClient();
  const remove = useMutation({
    meta: { error: t("body.deleteFailed") },
    mutationFn: api.deleteMeasurement,
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["measurements"] }),
  });
  const u = measureUnit(kind, unit);
  const newest = [...values].reverse();
  const del = (m: Measurement) => (
    <ConfirmDialog
      trigger={
        <Button variant="ghost" size="icon-sm" className="text-muted-foreground" aria-label={t("body.delete")} loading={remove.isPending && remove.variables === m.id}>
          <Trash2 />
        </Button>
      }
      title={t("body.deleteTitle", { value: `${formatMeasure(kind, m.value, unit)} ${u}` })}
      description={longDate(m.measuredAt)}
      confirmLabel={t("body.deleteConfirm")}
      cancelLabel={t("common.cancel")}
      destructive
      onConfirm={() => remove.mutate(m.id)}
    />
  );
  // From lg a table, with the change since the value before.
  if (lg)
    return (
      <Section title={t("body.history")}>
        <Table aria-label={t("body.history")}>
          <TableHeader>
            <TableRow>
              <TableHead>{t("body.date")}</TableHead>
              <TableHead className="text-right">{t("body.valueColumn")}</TableHead>
              <TableHead className="text-right">{t("body.change")}</TableHead>
              <TableHead>
                <span className="sr-only">{t("body.delete")}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {newest.map((m, i) => {
              const before = newest[i + 1];
              return (
                <TableRow key={m.id}>
                  <TableCell className="text-muted-foreground">{longDate(m.measuredAt)}</TableCell>
                  <TableCell className="text-right font-medium tabular-nums">
                    {formatMeasure(kind, m.value, unit)} {u}
                  </TableCell>
                  <TableCell className="text-right text-muted-foreground tabular-nums">
                    {before ? changeText(kind, before, m, unit) : "—"}
                  </TableCell>
                  <TableCell className="w-10 text-right">{del(m)}</TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </Section>
    );
  return (
    <Section title={t("body.history")}>
      <ul className="divide-y" aria-label={t("body.history")}>
        {newest.map((m, i) => (
          <li key={m.id} className="flex items-center gap-3 py-2 text-sm">
            <span className="flex-1 text-muted-foreground">{longDate(m.measuredAt)}</span>
            {newest[i + 1] && <span className="text-xs text-muted-foreground tabular-nums">{changeText(kind, newest[i + 1], m, unit)}</span>}
            <span className="font-medium tabular-nums">
              {formatMeasure(kind, m.value, unit)} {u}
            </span>
            {del(m)}
          </li>
        ))}
      </ul>
    </Section>
  );
}
