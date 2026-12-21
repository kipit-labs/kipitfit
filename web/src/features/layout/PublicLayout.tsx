import { useTranslation } from "react-i18next";
import { Link, Outlet, useLocation } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";

/** The shell of the pages a shared link opens while signed out: the brand and a way in. */
export function PublicLayout() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  return (
    <div className="flex min-h-svh flex-col">
      <header className="border-b pt-[env(safe-area-inset-top)]">
        <div className="mx-auto flex h-14 w-full max-w-3xl items-center justify-between px-4">
          <span className="font-semibold text-primary">kipitfit</span>
          <Button size="sm" variant="outline" asChild>
            <Link to="/login" state={{ from: pathname }}>
              {t("auth.loginLink")}
            </Link>
          </Button>
        </div>
      </header>
      <main className="mx-auto w-full max-w-3xl flex-1 px-4 pt-6 pb-[max(1.5rem,env(safe-area-inset-bottom))]">
        <Outlet />
      </main>
    </div>
  );
}
