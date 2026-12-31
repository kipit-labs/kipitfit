import { useQueryClient } from "@tanstack/react-query";
import {
  Bell,
  CalendarRange,
  ChartLine,
  ClipboardList,
  Dumbbell,
  FileUp,
  History,
  Library,
  LogOut,
  Ruler,
  Rss,
  ScrollText,
  ShieldCheck,
  SlidersHorizontal,
  UserRound,
  Users,
  type LucideIcon,
} from "lucide-react";
import { useEffect, useLayoutEffect } from "react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation, useNavigationType } from "react-router";
import { toast } from "sonner";
import { cn } from "cn";
import { AppShell, type AppShellGroup } from "@kipit-labs/kipitidy/app-shell";
import { DropdownMenuItem, DropdownMenuSeparator } from "@kipit-labs/kipitidy/dropdown-menu";
import { usePageFocus } from "@kipit-labs/kipitidy/page-focus";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { useSidebar } from "@kipit-labs/kipitidy/sidebar";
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

/** A nav entry, with the paths that are its pages; a path matches itself and what is under it, unless exact. `tab: false`
 * entries sit under More on phones. */
type Item = { href: string; icon: LucideIcon; label: string; paths?: string[]; exact?: boolean; tab?: boolean };

/** What is opened every day, then what sets it up, folded: the training plan, the settings, the admin's pages. The account
 * is under the person's name. */
const navOf = (admin: boolean): { label?: string; items: Item[] }[] => [
  {
    items: [
      { href: "/workout", icon: Dumbbell, label: "nav.workout", paths: ["/workout", "/live"] },
      { href: "/history", icon: History, label: "nav.history", paths: ["/history", "/workouts"] },
      { href: "/progress", icon: ChartLine, label: "nav.stats" },
      { href: "/measurements", icon: Ruler, label: "nav.body", tab: false },
      { href: "/feed", icon: Rss, label: "nav.feed" },
      { href: "/friends", icon: Users, label: "nav.friends", paths: ["/friends", "/users"], tab: false },
    ],
  },
  {
    label: "nav.plan",
    items: [
      { href: "/routines", icon: ClipboardList, label: "nav.routines", tab: false },
      { href: "/programs", icon: CalendarRange, label: "nav.programs", tab: false },
      { href: "/exercises", icon: Library, label: "nav.exercises", tab: false },
    ],
  },
  {
    label: "nav.settings",
    items: [
      { href: "/settings/training", icon: SlidersHorizontal, label: "settings.training", tab: false },
      { href: "/settings/notifications", icon: Bell, label: "push.title", tab: false },
      { href: "/import", icon: FileUp, label: "import.title", tab: false },
    ],
  },
  ...(admin
    ? [
        {
          label: "nav.admin",
          items: [
            { href: "/admin", icon: ShieldCheck, label: "nav.people", exact: true, tab: false },
            { href: "/admin/audit", icon: ScrollText, label: "nav.audit", tab: false },
          ],
        },
      ]
    : []),
];

/** A workout, an exercise, a person: their page names the tab itself. */
const named = /^\/(workouts|exercises|users)\/[^/]+$/;

const under = (path: string, { href, paths = [href], exact }: Item) => paths.some((p) => path === p || (!exact && path.startsWith(p + "/")));

/**
 * The signed-in app: an icon rail from md, a full sidebar from lg, a bottom tab bar on phones (Workout, History, Stats,
 * Feed, the rest under More). The running workout sits in the sidebar's footer from lg (the live page has its own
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

  const groups = navOf(isAdmin(me));
  const nav: AppShellGroup[] = groups.map((g) => ({
    ...(g.label && { label: t(g.label), fold: true }),
    items: g.items.map((i) => ({
      href: i.href,
      icon: i.icon,
      tab: i.tab,
      label: t(i.label),
      // The page itself is announced as such; a page under it (a workout under History) highlights it as its section.
      current: path === i.href,
      active: under(path, i),
      // A waiting friend request counts on Friends, and on phones on Feed too: More hides the other.
      ...((i.href === "/friends" || (phone && i.href === "/feed")) &&
        requests > 0 && { badge: requests, badgeLabel: t("friends.requestCount", { count: requests }) }),
    })),
  }));
  const label = path === "/settings" ? "nav.userAccount" : groups.flatMap((g) => g.items).find((i) => under(path, i))?.label;
  usePageTitle(named.test(path) ? undefined : label ? t(label) : "");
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
      moreLabel={t("nav.more")}
      navLabel={t("nav.main")}
      skipLabel={t("nav.skip")}
      collapse="md"
      // Link, not NavLink: the shell sets aria-current itself, from `current` and `active`.
      renderLink={(item, children) => <Link to={item.href}>{children}</Link>}
      header={
        <SidebarBrand
          logo={<img src="/icon.svg" alt="" className="rounded-[27%] dark:ring-1 dark:ring-white/25" />}
          name="kipitfit"
          version={__APP_VERSION__}
        />
      }
      footer={
        <>
          {/* From lg only: the rail would clip it; the bar at the bottom shows it. */}
          {panel && <LivePanel live={live} resume={resume} />}
          <UserMenu />
        </>
      }
    >
      {import.meta.env.MODE === "demo" && <DemoBanner />}
      {live?.rest && <RestClock rest={live.rest} />}
      <div className="flex-1">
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
  const { setOpenMobile } = useSidebar();
  const signOut = useSignOut(useErrorToast()());
  return (
    <SidebarUser person={me} src={usePicture()(me)} detail={me.email} label={t("nav.user", { name: me.name })}>
      <DropdownMenuItem asChild onSelect={() => setOpenMobile(false)}>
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
