import { useQueryClient } from "@tanstack/react-query";
import {
  Calculator,
  ChartLine,
  ClipboardList,
  Dumbbell,
  History,
  Library,
  Ruler,
  Rss,
  Settings,
  ShieldCheck,
  Users,
} from "lucide-react";
import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation, useMatches } from "react-router";
import { toast } from "sonner";
import { cn } from "cn";
import { AppShell, type AppShellGroup } from "@kipit-labs/kipitidy/app-shell";
import { useIsMobile } from "@kipit-labs/kipitidy/use-mobile";
import { useConnections } from "@kipit-labs/social";

import { useMe } from "@/lib/auth";
import { routinesQuery } from "@/lib/routines";
import { flush, onFinishSaved, useLive } from "@/features/live/store";
import { useWakeLock } from "@/features/live/useWakeLock";
import { LiveBar, LivePanel, RestClock } from "@/features/live/RestBar";

/** A route's `handle`: how wide its page may grow from md (a Tailwind max-width class), else `max-w-6xl`. */
export type PageHandle = { width?: string };

/** Each nav entry with the paths that are its pages; a path matches itself and what is under it. */
const groups = [
  {
    label: "nav.train",
    items: [
      { href: "/workout", icon: Dumbbell, label: "nav.workout", paths: ["/workout", "/live"] },
      { href: "/routines", icon: ClipboardList, label: "nav.routines", paths: ["/routines"], tab: false },
      { href: "/history", icon: History, label: "nav.history", paths: ["/history", "/workouts"], tab: false },
      { href: "/exercises", icon: Library, label: "nav.exercises", paths: ["/exercises"], tab: false },
      { href: "/tools", icon: Calculator, label: "nav.tools", paths: ["/tools"], tab: false },
    ],
  },
  {
    label: "nav.progress",
    items: [
      { href: "/progress", icon: ChartLine, label: "nav.stats", paths: ["/progress"] },
      { href: "/measurements", icon: Ruler, label: "nav.body", paths: ["/measurements"], tab: false },
    ],
  },
  {
    label: "nav.social",
    items: [
      { href: "/feed", icon: Rss, label: "nav.feed", paths: ["/feed"] },
      { href: "/friends", icon: Users, label: "nav.friends", paths: ["/friends", "/users"], tab: false },
    ],
  },
  {
    label: "nav.account",
    items: [
      { href: "/settings", icon: Settings, label: "nav.settings", paths: ["/settings", "/import"] },
      { href: "/admin", icon: ShieldCheck, label: "nav.admin", paths: ["/admin"], tab: false },
    ],
  },
];

const under = (path: string, paths: string[]) => paths.some((p) => path === p || path.startsWith(p + "/"));

/**
 * The signed-in app: a sidebar from md, a bottom tab bar on phones (Workout, Stats, Feed, Settings, the rest under
 * More). The running workout sits in the sidebar's footer, or in one bar over the tabs.
 */
export function Layout() {
  const { t } = useTranslation();
  const path = useLocation().pathname;
  const me = useMe();
  const live = useLive(me.id);
  useWakeLock(!!live && !live.edit); // the phone sits on a bench between sets
  const qc = useQueryClient();
  const phone = useIsMobile();
  const requests = useConnections().data?.incoming.length ?? 0;
  const width = useMatches()
    .map((m) => (m.handle as PageHandle | undefined)?.width)
    .filter(Boolean)
    .at(-1);
  // Finishes saved offline go out when the app opens and when the signal comes back.
  useEffect(() => {
    onFinishSaved(() => {
      toast.success(t("live.saved"));
      void qc.invalidateQueries({ queryKey: routinesQuery.queryKey });
      void qc.invalidateQueries({ queryKey: ["progress"] });
      void qc.invalidateQueries({ queryKey: ["workouts"] });
    });
    const send = () => void flush(me.id);
    send();
    addEventListener("online", send);
    return () => removeEventListener("online", send);
  }, [me.id, qc, t]);

  const nav: AppShellGroup[] = groups.map((g) => ({
    label: t(g.label),
    items: g.items
      .filter((i) => i.href !== "/admin" || me.isAdmin)
      .map(({ paths, label, ...i }) => ({
        ...i,
        label: t(label),
        // On phones a tab stands for its whole group, as the Workout tab did for the history and the library.
        active: under(path, i.tab === false || !phone ? paths : g.items.flatMap((x) => x.paths)),
        badge: i.href === "/friends" && requests > 0 ? requests : undefined,
      })),
  }));
  const resume = !!live && path !== "/live";
  const bar = phone && !!live && (resume || !!live.rest);
  return (
    <AppShell
      nav={nav}
      moreLabel={t("nav.more")}
      renderLink={(item, children) => <Link to={item.href}>{children}</Link>}
      header={<span className="px-2 pt-1 font-heading text-lg font-semibold text-primary">kipitfit</span>}
      // From md only: on phones the footer would land in More, and the bar over the tabs shows it.
      footer={live && !phone ? <LivePanel live={live} resume={resume} /> : undefined}
    >
      {live?.rest && <RestClock rest={live.rest} />}
      <div className={cn("mx-auto w-full flex-1 px-4 pt-[max(1.5rem,env(safe-area-inset-top))] pb-8", width ?? "max-w-6xl", bar && "pb-24")}>
        <Outlet />
      </div>
      {bar && (
        <div className="fixed inset-x-0 bottom-(--tab-bar-height) z-30">
          <LiveBar live={live} resume={resume} />
        </div>
      )}
    </AppShell>
  );
}

export function PageTitle({ children, className }: { children: React.ReactNode; className?: string }) {
  return <h1 className={cn("mb-6 font-heading text-2xl font-semibold", className)}>{children}</h1>;
}
