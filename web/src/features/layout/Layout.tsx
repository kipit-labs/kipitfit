import { useQueryClient } from "@tanstack/react-query";
import {
  CalendarRange,
  ChartLine,
  ClipboardList,
  Dumbbell,
  History,
  Library,
  LogOut,
  Ruler,
  Rss,
  Settings,
  ShieldCheck,
  UserRound,
  Users,
} from "lucide-react";
import { useEffect, useLayoutEffect } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation, useMatches, useNavigationType } from "react-router";
import { toast } from "sonner";
import { cn } from "cn";
import { AppShell, type AppShellGroup } from "@kipit-labs/kipitidy/app-shell";
import { DropdownMenuItem, DropdownMenuSeparator } from "@kipit-labs/kipitidy/dropdown-menu";
import { usePageFocus } from "@kipit-labs/kipitidy/page-focus";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { SidebarBrand } from "@kipit-labs/kipitidy/sidebar-brand";
import { SidebarUser } from "@kipit-labs/kipitidy/sidebar-user";
import { useIsMobile } from "@kipit-labs/kipitidy/use-mobile";
import { useErrorToast, useSignOut } from "@kipit-labs/accounts";
import { useConnections, usePicture } from "@kipit-labs/social";

import { DemoBanner } from "@/demo/DemoBanner";
import { isAdmin, type Program } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { useLg } from "@/lib/media";
import { routinesQuery } from "@/lib/routines";
import { lastOf, programsQuery } from "@/lib/programs";
import { recentQuery } from "@/lib/suggest";
import { flush, onFinishSaved, useLive } from "@/features/live/store";
import { useWakeLock } from "@/features/live/useWakeLock";
import { LiveBar, LivePanel, RestClock } from "@/features/live/RestBar";

/** A route's `handle`: how wide its page may grow from md (a Tailwind max-width class), else `max-w-6xl`. */
export type PageHandle = { width?: string };

/** Each nav entry with the paths that are its pages; a path matches itself and what is under it. The entries that are no
 * tab on phones are reached there from a page of their group's first tab. */
const groups = [
  {
    label: "nav.train",
    items: [
      { href: "/workout", icon: Dumbbell, label: "nav.workout", paths: ["/workout", "/live"] },
      { href: "/routines", icon: ClipboardList, label: "nav.routines", paths: ["/routines"], tab: false },
      { href: "/programs", icon: CalendarRange, label: "nav.programs", paths: ["/programs"], tab: false },
      { href: "/history", icon: History, label: "nav.history", paths: ["/history", "/workouts"] },
      { href: "/exercises", icon: Library, label: "nav.exercises", paths: ["/exercises"], tab: false },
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

/** A workout, an exercise, a person, Security: their page names the tab itself. */
const named = /^\/(workouts|exercises|users|settings)\/[^/]+$/;

const under = (path: string, paths: string[]) => paths.some((p) => path === p || path.startsWith(p + "/"));

/**
 * The signed-in app: an icon rail from md, a full sidebar from lg, a bottom tab bar on phones (Workout, History, Stats,
 * Feed, Settings). The running workout sits in the sidebar's footer from lg (the live page has its own
 * rail there), else in one bar at the bottom of the page, over the tabs.
 */
export function Layout() {
  const { t } = useTranslation();
  const path = useLocation().pathname;
  const me = useMe();
  const live = useLive(me.id);
  useWakeLock(!!live && !live.edit); // the phone sits on a bench between sets
  const qc = useQueryClient();
  const phone = useIsMobile();
  const lg = useLg();
  const requests = useConnections().data?.incoming.length ?? 0;
  const width = useMatches()
    .map((m) => (m.handle as PageHandle | undefined)?.width)
    .filter(Boolean)
    .at(-1);
  // Finishes saved offline go out when the app opens and when the signal comes back.
  useEffect(() => {
    onFinishSaved(({ workout }) => {
      toast.success(t("live.saved"));
      void qc.invalidateQueries({ queryKey: routinesQuery.queryKey });
      // Out of the outbox: the program counts it here until the server's answer is back.
      const day = workout.program;
      if (day) qc.setQueryData(programsQuery.queryKey, (ps?: Program[]) => ps?.map((p) => ({ ...p, last: lastOf(p, [{ ...day, doneAt: workout.endedAt }]) })));
      void qc.invalidateQueries({ queryKey: programsQuery.queryKey });
      void qc.invalidateQueries({ queryKey: recentQuery.queryKey });
      void qc.invalidateQueries({ queryKey: ["progress"] });
      void qc.invalidateQueries({ queryKey: ["workouts"] });
    });
    const send = () => void flush(me.id);
    send();
    addEventListener("online", send);
    return () => removeEventListener("online", send);
  }, [me.id, qc, t]);

  const group = groups.find((g) => g.items.some((i) => under(path, i.paths)));
  const item = group?.items.find((i) => under(path, i.paths));
  // On phones a tab stands for the entries reached from it too: Workout for the library.
  const section = phone && item?.tab === false ? group?.items[0] : item;
  // Where a waiting friend request is counted: Friends, on phones the tab it is reached from.
  const social = phone ? "/feed" : "/friends";
  const nav: AppShellGroup[] = groups.map((g) => ({
    label: t(g.label),
    items: g.items
      .filter((i) => (i.href !== "/admin" || isAdmin(me)) && !(phone && i.tab === false))
      .map((i) => ({
        href: i.href,
        icon: i.icon,
        tab: i.tab,
        label: t(i.label),
        // The page itself is announced as such; a page under it (a workout under History) highlights it as its section.
        current: path === i.href,
        active: i.href === section?.href,
        ...(i.href === social && requests > 0 && { badge: requests, badgeLabel: t("friends.requestCount", { count: requests }) }),
      })),
  }));
  usePageTitle(named.test(path) ? undefined : item ? t(item.label) : "");
  usePageFocus(path);
  // A new page opens at its top; back and forward, the browser restores the position itself.
  const back = useNavigationType() === "POP";
  useLayoutEffect(() => {
    if (!back) scrollTo(0, 0);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- with `back`, a filter used after going back would jump to the top
  }, [path]);
  const resume = !!live && path !== "/live";
  const panel = !!live && lg && resume;
  const bar = !!live && !lg && (resume || !!live.rest);
  return (
    <AppShell
      nav={nav}
      navLabel={t("nav.main")}
      skipLabel={t("nav.skip")}
      collapse="md"
      // Link, not NavLink: the shell sets aria-current itself, from `current` and `active`.
      renderLink={(item, children) => <Link to={item.href}>{children}</Link>}
      // None on phones, where either would bring a More tab: Settings has the version and signing out.
      header={
        !phone && (
          <SidebarBrand
            logo={<img src="/icon.svg" alt="" className="rounded-[27%] dark:ring-1 dark:ring-white/25" />}
            name="kipitfit"
            version={__APP_VERSION__}
          />
        )
      }
      footer={
        !phone && (
          <>
            {/* From lg only: the rail would clip it; the bar at the bottom shows it. */}
            {panel && <LivePanel live={live} resume={resume} />}
            <UserMenu />
          </>
        )
      }
    >
      {import.meta.env.MODE === "demo" && <DemoBanner />}
      {live?.rest && <RestClock rest={live.rest} />}
      <div className={cn("mx-auto w-full flex-1 px-4 pt-[max(1.5rem,env(safe-area-inset-top))] pb-8", width ?? "max-w-6xl")}>
        <Outlet />
      </div>
      {bar && (
        <div className="sticky bottom-(--tab-bar-height) z-30">
          <LiveBar live={live} resume={resume} />
        </div>
      )}
    </AppShell>
  );
}

/** Who is signed in, at the bottom of the sidebar: their account, and signing out. */
function UserMenu() {
  const { t } = useTranslation();
  const me = useMe();
  const signOut = useSignOut(useErrorToast()());
  return (
    <SidebarUser person={me} src={usePicture()(me)} detail={me.email} label={t("nav.user", { name: me.name })}>
      <DropdownMenuItem asChild>
        <Link to="/settings">
          <UserRound aria-hidden />
          {t("nav.userAccount")}
        </Link>
      </DropdownMenuItem>
      <DropdownMenuSeparator />
      <DropdownMenuItem variant="destructive" onSelect={() => signOut.mutate()}>
        <LogOut aria-hidden />
        {t("nav.signOut")}
      </DropdownMenuItem>
    </SidebarUser>
  );
}

export function PageTitle({ children, className }: { children: React.ReactNode; className?: string }) {
  return <h1 className={cn("mb-6 font-heading text-2xl font-semibold", className)}>{children}</h1>;
}
