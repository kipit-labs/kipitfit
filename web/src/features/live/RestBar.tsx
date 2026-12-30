import { ChevronRight } from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";

import { formatDuration } from "@/lib/units";
import { elapsedS, type Live } from "@/features/live/model";
import { restOver } from "@/features/live/signal";
import { dispatch } from "@/features/live/store";
import { useNow } from "@/features/live/useNow";
import { useRestPush } from "@/features/live/useRestPush";

type Rest = NonNullable<Live["rest"]>;

/** Ends the rest when it runs out, with the beep, and has it pushed while the app is in the background. Mounted once. */
export function RestClock({ rest }: { rest: Rest }) {
  const now = useNow(250);
  useRestPush(rest.endsAt);
  // A rest already over when the app opens (a reload, a locked phone) ends quietly.
  const [stale] = useState(() => rest.endsAt <= Date.now());
  const over = rest.endsAt <= now;
  useEffect(() => {
    if (!over) return;
    if (!stale) restOver();
    dispatch({ type: "restEnd" });
  }, [over, stale]);
  return null;
}

/** Seconds left of the rest, by the quarter second. */
function useLeft(rest: Rest) {
  return Math.ceil((rest.endsAt - useNow(250)) / 1000);
}

function useTitle(live: Live) {
  const { t } = useTranslation();
  return live.edit ? t("live.editing", { title: live.edit.title }) : (live.routine?.name ?? t("live.defaultTitle"));
}

/** Back to the live workout: its title, how long it has run, "Resume". */
function ResumeLink({ live, className }: { live: Live; className?: string }) {
  const { t } = useTranslation();
  const now = useNow();
  const title = useTitle(live);
  return (
    <Link to="/live" className={className}>
      <span className="min-w-0 flex-1 truncate font-medium">{title}</span>
      <span className="tabular-nums">{formatDuration(elapsedS(live, now))}</span>
      <span className="font-medium">{t("live.resume")}</span>
      <ChevronRight className="size-4 shrink-0" aria-hidden />
    </Link>
  );
}

function RestButtons({ className }: { className?: string }) {
  const { t } = useTranslation();
  return (
    <div className={className}>
      <Button variant="outline" onClick={() => dispatch({ type: "restAdjust", by: -15, now: Date.now() })}>
        {t("live.minus15")}
      </Button>
      <Button variant="outline" onClick={() => dispatch({ type: "restAdjust", by: 15, now: Date.now() })}>
        {t("live.plus15")}
      </Button>
      <Button variant="secondary" onClick={() => dispatch({ type: "restEnd" })}>
        {t("live.skip")}
      </Button>
    </div>
  );
}

/** The time left, big enough to read from the bench. */
function RestLeft({ left }: { left: number }) {
  return <span className="block text-2xl leading-tight font-semibold tabular-nums">{formatDuration(left)}</span>;
}

function RestProgress({ rest, left, className }: { rest: Rest; left: number; className?: string }) {
  return (
    <div className={className}>
      <div className="h-full bg-primary transition-[width]" style={{ width: `${Math.min(100, (left / rest.totalS) * 100)}%` }} />
    </div>
  );
}

/**
 * Phones: one bar over the tab bar for the running workout. Off its screen, the way back to it; resting, the rest
 * timer (−15 s, +15 s, skip), with the way back above the time left.
 */
export function LiveBar({ live, resume }: { live: Live; resume: boolean }) {
  if (live.rest) return <RestBar rest={live.rest} live={resume ? live : undefined} />;
  if (!resume) return null;
  return (
    <ResumeLink
      live={live}
      className="flex items-center gap-2 border-t bg-primary px-4 py-2 text-sm text-primary-foreground outline-none focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset"
    />
  );
}

/** Off the workout's screen, the whole left of the bar leads back to it. */
function RestResume({ live, left }: { live: Live; left: number }) {
  const { t } = useTranslation();
  const title = useTitle(live);
  return (
    <Link to="/live" className="-mx-1 min-w-0 flex-1 rounded-md px-1 outline-none focus-visible:ring-3 focus-visible:ring-ring/50">
      <span className="flex items-center gap-0.5 text-xs font-medium text-primary">
        <span className="truncate">{title}</span>
        <ChevronRight className="size-3.5 shrink-0" aria-hidden />
      </span>{" "}
      <RestLeft left={left} /> <span className="sr-only">{t("live.resume")}</span>
    </Link>
  );
}

function RestBar({ rest, live }: { rest: Rest; live?: Live }) {
  const { t } = useTranslation();
  const left = useLeft(rest);
  if (left <= 0) return null;
  return (
    <div role="timer" aria-label={t("live.rest")} className="relative border-t bg-background/95 px-4 py-2 backdrop-blur">
      <RestProgress rest={rest} left={left} className="absolute inset-x-0 top-0 h-1 bg-muted" />
      <div className="flex items-center gap-2">
        {live ? (
          <RestResume live={live} left={left} />
        ) : (
          <div className="min-w-0 flex-1">
            <span className="block text-xs text-muted-foreground">{t("live.rest")}</span>
            <RestLeft left={left} />
          </div>
        )}
        <RestButtons className="flex gap-2" />
      </div>
    </div>
  );
}

/** From md, in the sidebar's footer: the running workout, the way back to it, and the rest timer. */
export function LivePanel({ live, resume }: { live: Live; resume: boolean }) {
  const now = useNow();
  const title = useTitle(live);
  return (
    <div className="space-y-2 rounded-lg border bg-background p-3 text-sm">
      {resume ? (
        <ResumeLink
          live={live}
          className="-m-1 flex items-center gap-1.5 rounded-md p-1 text-primary outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
        />
      ) : (
        <p className="flex gap-1.5">
          <span className="min-w-0 flex-1 truncate font-medium">{title}</span>
          <span className="tabular-nums">{formatDuration(elapsedS(live, now))}</span>
        </p>
      )}
      {live.rest && <RestPanel rest={live.rest} />}
    </div>
  );
}

export function RestPanel({ rest }: { rest: Rest }) {
  const { t } = useTranslation();
  const left = useLeft(rest);
  if (left <= 0) return null;
  return (
    <div role="timer" aria-label={t("live.rest")} className="space-y-2">
      <RestLeft left={left} />
      <RestProgress rest={rest} left={left} className="h-1.5 overflow-hidden rounded-full bg-muted" />
      <RestButtons className="grid grid-cols-3 gap-1.5" />
    </div>
  );
}
