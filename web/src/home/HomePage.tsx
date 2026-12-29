import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { FlagFR, FlagGB } from "./flags";
import { Barbell, LiveSet } from "./Hero";
import { FeedPanel, RecordsPanel, RoutinePanel } from "./panels";

/** Each language is named in itself, so it can be found whatever is shown. */
const languageOptions = [
  { value: "en", label: "English", Flag: FlagGB },
  { value: "fr", label: "Français", Flag: FlagFR },
];

/**
 * The landing page signed-out visitors get at "/", prerendered (scripts/prerender.mjs): no React reaches them. open is
 * whether anyone may sign up on this server; else there is only signing in.
 */
export function HomePage({ open }: { open: boolean }) {
  const { t } = useTranslation();
  return (
    <div className="bg-paper font-sans text-ink antialiased">
      <Header open={open} />
      <main>
        <Hero open={open} />
        <Section title={t("home.plan.title")} aside={<RoutinePanel />}>
          <p>{t("home.plan.routines")}</p>
          <p>{t("home.plan.live")}</p>
        </Section>
        <Section title={t("home.records.title")} aside={<RecordsPanel />} flip>
          <p>{t("home.records.text")}</p>
          <p>{t("home.records.stats")}</p>
        </Section>
        <Section title={t("home.friends.title")} aside={<FeedPanel />}>
          <p>{t("home.friends.feed")}</p>
          <p>{t("home.friends.visibility")}</p>
        </Section>
        <Details />
        <Closing open={open} />
      </main>
      <Footer />
    </div>
  );
}

function Header({ open }: { open: boolean }) {
  const { t, i18n } = useTranslation();
  const filled = "rounded-full bg-mint px-4 py-2 text-[#16161a] hover:bg-[#6be3c6]";
  return (
    <header className="hero absolute inset-x-0 top-0 z-20 mx-auto flex max-w-7xl items-center justify-between gap-3 px-4 py-4 text-[#f7f2f8] sm:px-8">
      <a href="/" className="flex items-center gap-2 rounded-md font-display text-lg font-bold tracking-tight">
        <img src="/icon.svg" alt="" className="size-7 rounded-md ring-1 ring-white/20" />
        kipitfit
      </a>
      <nav className="flex items-center gap-1 text-sm font-medium" aria-label={t("home.account")}>
        {/* Plain links: the server remembers the choice and serves the page in that language. */}
        <span className="mr-1 flex items-center">
          {languageOptions.map(({ value, label, Flag }) => (
            <a
              key={value}
              href={`/?lang=${value}`}
              hrefLang={value}
              lang={value}
              aria-label={label}
              title={label}
              aria-current={i18n.language === value ? "true" : undefined}
              className="grid h-9 w-10 place-items-center rounded-full hover:bg-white/10 aria-[current]:bg-white/15"
            >
              <Flag className="h-3 w-4.5 rounded-[2px]" />
            </a>
          ))}
        </span>
        <a href="/login" className={open ? "rounded-full px-3 py-2 hover:bg-white/10" : filled}>
          {t("auth.loginLink")}
        </a>
        {/* On phones the hero's, right under, is enough. */}
        {open && (
          <a href="/register" className={`max-sm:hidden ${filled}`}>
            {t("home.createAccount")}
          </a>
        )}
      </nav>
    </header>
  );
}

function Hero({ open }: { open: boolean }) {
  const { t } = useTranslation();
  return (
    <section className="hero overflow-hidden bg-plum text-[#f7f2f8]">
      <div className="mx-auto grid max-w-7xl px-4 pt-28 pb-12 sm:px-8 lg:min-h-[min(50rem,100svh)] lg:grid-cols-12 lg:items-center lg:pt-20 lg:pb-14">
        <div className="relative z-10 lg:col-span-6">
          <h1 className="font-display text-[clamp(3.25rem,7.4vw,6.5rem)] leading-[0.92] font-bold tracking-[-0.035em] whitespace-pre-line">
            {t("home.hero.title")}
          </h1>
          <p className="mt-6 max-w-[32rem] text-lg leading-relaxed text-pretty text-[#d3c6d8]">{t("home.hero.text")}</p>
          <div className="mt-8 flex flex-wrap items-center gap-2">
            <a href={open ? "/register" : "/login"} className="rounded-full bg-mint px-6 py-3 font-semibold text-[#16161a] hover:bg-[#6be3c6]">
              {t(open ? "home.createAccount" : "auth.loginLink")}
            </a>
            {open && (
              <a href="/login" className="rounded-full px-5 py-3 font-medium hover:bg-white/10">
                {t("auth.loginLink")}
              </a>
            )}
          </div>
        </div>
        <div className="relative mt-10 lg:col-span-6 lg:mt-0">
          {/* The bar runs off the right edge of the screen. */}
          <div className="-mr-4 ml-[-12%] sm:-mr-8 lg:-mr-[calc(max(0px,(100vw-80rem)/2)+2rem)] lg:-ml-24">
            <Barbell />
          </div>
          <div className="relative z-10 mx-auto -mt-[16%] max-w-[27rem] sm:mr-4 lg:-mt-[24%] lg:mr-0">
            <LiveSet />
          </div>
        </div>
      </div>
    </section>
  );
}

function Section({ title, children, aside, flip }: { title: string; children: ReactNode; aside: ReactNode; flip?: boolean }) {
  return (
    <section className="mx-auto grid max-w-7xl items-center gap-10 px-4 py-14 sm:px-8 lg:grid-cols-12 lg:gap-12 lg:py-20">
      <div className={flip ? "lg:order-2 lg:col-span-5 lg:col-start-8" : "lg:col-span-5"}>
        <h2 className="font-display text-[clamp(2rem,4vw,3.25rem)] leading-none font-bold tracking-[-0.03em] text-balance">{title}</h2>
        <div className="mt-5 max-w-[36rem] space-y-4 text-lg leading-relaxed text-pretty text-ink-soft">{children}</div>
      </div>
      <div className={flip ? "min-w-0 lg:order-1 lg:col-span-7" : "min-w-0 lg:col-span-6 lg:col-start-7"}>{aside}</div>
    </section>
  );
}

// Translated under home.details.<key>.
const details = ["plates", "offline", "library", "body", "import", "alerts"] as const;

function Details() {
  const { t } = useTranslation();
  return (
    <section className="mx-auto max-w-7xl px-4 pb-20 sm:px-8 lg:pb-28">
      <div className="border-t border-line pt-14 lg:pt-20">
        <h2 className="max-w-[18ch] font-display text-[clamp(2rem,4vw,3.25rem)] leading-none font-bold tracking-[-0.03em] text-balance">{t("home.details.title")}</h2>
        <dl className="mt-12 grid gap-x-12 gap-y-10 sm:grid-cols-2 lg:grid-cols-3">
          {details.map((d) => (
            <div key={d}>
              <dt className="font-display text-xl font-semibold tracking-tight">{t(`home.details.${d}.term`)}</dt>
              <dd className="mt-2 leading-relaxed text-pretty text-ink-soft">{t(`home.details.${d}.text`)}</dd>
            </div>
          ))}
        </dl>
      </div>
    </section>
  );
}

function Closing({ open }: { open: boolean }) {
  const { t } = useTranslation();
  return (
    <section className="hero bg-plum text-[#f7f2f8]">
      <div className="mx-auto flex max-w-7xl flex-col items-start px-4 py-20 sm:px-8 lg:py-28">
        <h2 className="max-w-[14ch] font-display text-[clamp(2.5rem,6vw,5rem)] leading-[0.95] font-bold tracking-[-0.035em] text-balance">{t("home.closing.title")}</h2>
        <p className="mt-5 max-w-[32rem] text-lg leading-relaxed text-[#d3c6d8]">{t(open ? "home.closing.open" : "home.closing.closed")}</p>
        <div className="mt-8 flex flex-wrap items-center gap-2">
          <a href={open ? "/register" : "/login"} className="rounded-full bg-mint px-6 py-3 font-semibold text-[#16161a] hover:bg-[#6be3c6]">
            {t(open ? "home.createAccount" : "auth.loginLink")}
          </a>
          {open && (
            <a href="/login" className="rounded-full px-5 py-3 font-medium hover:bg-white/10">
              {t("auth.loginLink")}
            </a>
          )}
        </div>
      </div>
    </section>
  );
}

function Footer() {
  const { t } = useTranslation();
  return (
    <footer className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4 px-4 py-8 text-sm text-ink-soft sm:px-8">
      <span className="flex items-center gap-2">
        <img src="/icon.svg" alt="" className="size-5 rounded" />
        kipitfit
      </span>
      <a href="https://github.com/kipit-labs/kipitfit" className="rounded underline-offset-4 hover:text-ink hover:underline">
        {t("home.source")}
      </a>
    </footer>
  );
}
