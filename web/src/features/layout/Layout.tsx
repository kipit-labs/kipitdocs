import { useSignOut } from "@kipit-labs/accounts";
import { Files, FolderSymlink, Inbox, LogOut, Settings, ShieldCheck, Tags, Trash2, UserRound, Users } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, Outlet, ScrollRestoration, useLocation } from "react-router";
import { toast } from "sonner";
import { AppShell } from "@kipit-labs/kipitidy/app-shell";
import { DropdownMenuItem, DropdownMenuSeparator } from "@kipit-labs/kipitidy/dropdown-menu";
import { usePageFocus } from "@kipit-labs/kipitidy/page-focus";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { useSidebar } from "@kipit-labs/kipitidy/sidebar";
import { SidebarBrand } from "@kipit-labs/kipitidy/sidebar-brand";
import { SidebarUser } from "@kipit-labs/kipitidy/sidebar-user";

import { DemoBanner } from "@/demo/DemoBanner";
import { useCounts } from "@/features/documents/useCounts";
import { useRequests } from "@/features/friends/requests";
import { SocialProvider } from "@/features/friends/SocialProvider";
import { isAdmin, pictureOf } from "@/lib/api";
import { useFriendsOn, useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { useOnline } from "@/lib/online";

/** The nav entries, each with the path its pages are under; `tab: false` ones are under More on phones, `friends` ones
 * there only when people can have some. */
const items = [
  { href: "/", icon: Files, label: "nav.documents", under: "/documents/" },
  { href: "/to-sort", icon: Inbox, label: "nav.toSort", under: "/to-sort/" },
  { href: "/shared", icon: FolderSymlink, label: "nav.shared", under: "/shared/", friends: true },
  { href: "/tag-rules", icon: Tags, label: "nav.tagRules", under: "/tag-rules/", tab: false },
  { href: "/trash", icon: Trash2, label: "nav.trash", under: "/trash/", tab: false },
  { href: "/friends", icon: Users, label: "nav.friends", under: "/friends/", tab: false, friends: true },
  { href: "/settings", icon: Settings, label: "nav.settings", under: "/settings/", tab: false },
  { href: "/admin", icon: ShieldCheck, label: "nav.admin", under: "/admin/", tab: false },
];

/** The signed-in app: an icon rail from md, a full sidebar from lg, a bottom tab bar on phones. */
export function Layout() {
  const { t } = useTranslation();
  const path = useLocation().pathname;
  const me = useMe();
  const online = useOnline();
  const toSort = useCounts();
  const friendsOn = useFriendsOn();
  const requests = useRequests();
  const item = items.find((i) => path === i.href || path.startsWith(i.under));
  // A document's page names itself.
  usePageTitle(path.startsWith("/documents/") ? undefined : item && t(item.label));
  usePageFocus(path);
  return (
    <AppShell
      nav={[
        {
          items: items
            .filter((i) => (i.href !== "/admin" || isAdmin(me)) && (!i.friends || friendsOn))
            .map((i) => ({
              href: i.href, icon: i.icon, label: t(i.label), current: path === i.href, active: i === item,
              tab: i.tab,
              ...(i.href === "/to-sort" && toSort > 0 && { badge: toSort, badgeLabel: t("documents.toSortCount", { count: toSort }) }),
              ...(i.href === "/friends" && requests > 0 && { badge: requests, badgeLabel: t("friends.requests", { count: requests }) }),
            })),
        },
      ]}
      moreLabel={t("nav.more")}
      navLabel={t("nav.main")}
      skipLabel={t("nav.skip")}
      collapse="md"
      // Link, not NavLink: the shell sets aria-current itself, from `current` and `active`.
      renderLink={(item, children) => <Link to={item.href}>{children}</Link>}
      header={
        <SidebarBrand
          logo={<img src="/icon.svg" alt="" className="rounded-[27%] dark:ring-1 dark:ring-white/25" />}
          name="kipitdocs"
          version={__APP_VERSION__}
        />
      }
      footer={<UserMenu />}
    >
      {import.meta.env.MODE === "demo" && <DemoBanner />}
      {/* Kept on screen so the change is read out; what the app showed stays, said to be maybe out of date. */}
      <p role="status" className="shrink-0 bg-muted text-center text-sm">
        {!online && <span className="block px-4 py-1.5">{t("errors.offlineStale")}</span>}
      </p>
      <div className="flex-1">
        <SocialProvider>
          <Outlet />
        </SocialProvider>
      </div>
      {/* A link opens its page at the top; back and forward, where it was left. */}
      <ScrollRestoration />
    </AppShell>
  );
}

/** Who is signed in, at the bottom of the sidebar: their account, and signing out. */
function UserMenu() {
  const { t } = useTranslation();
  const me = useMe();
  const { setOpenMobile } = useSidebar();
  const signOut = useSignOut((err) => toast.error(t("errors.generic"), { description: errorMessage(err) }));
  return (
    <SidebarUser person={me} src={pictureOf(me)} detail={me.email} label={t("nav.user", { name: me.name })}>
      <DropdownMenuItem asChild onSelect={() => setOpenMobile(false)}>
        <Link to="/settings">
          <UserRound aria-hidden />
          {t("nav.account")}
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
