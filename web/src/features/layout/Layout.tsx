import { useSignOut } from "@kipit-labs/accounts";
import { Files, FolderSymlink, Inbox, LogOut, Settings, ShieldCheck, Tags, Trash2, UserPlus, UserRound, Users } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, Outlet, ScrollRestoration, useLocation } from "react-router";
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
import { NewSpace } from "@/features/spaces/NewSpace";
import { Switcher } from "@/features/spaces/Switcher";
import { useSpace, useSpaces } from "@/features/spaces/useSpace";
import { isAdmin, pictureOf } from "@/lib/api";
import { useFriendsOn, useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { useOnline } from "@/lib/online";

/** The nav entries, each with the path its pages are under; `tab: false` ones are under More on phones. Those of the space
 * the app is in come first, a viewer's without what changes it. */
const navOf = ({ base, canEdit }: { base: string; canEdit: boolean }, friends: boolean) => [
  { href: base || "/", icon: Files, label: "nav.documents", under: `${base}/documents/` },
  ...(canEdit ? [{ href: `${base}/to-sort`, icon: Inbox, label: "nav.toSort", under: `${base}/to-sort/` }] : []),
  ...(base ? [{ href: `${base}/members`, icon: Users, label: "nav.members", under: `${base}/members/` }] : []),
  ...(!base && friends ? [{ href: "/shared", icon: FolderSymlink, label: "nav.shared", under: "/shared/" }] : []),
  ...(canEdit
    ? [
        { href: `${base}/tag-rules`, icon: Tags, label: "nav.tagRules", under: `${base}/tag-rules/`, tab: false },
        { href: `${base}/trash`, icon: Trash2, label: "nav.trash", under: `${base}/trash/`, tab: false },
      ]
    : []),
  ...(friends ? [{ href: "/friends", icon: UserPlus, label: "nav.friends", under: "/friends/", tab: false }] : []),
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
  const space = useSpace();
  const shares = (useSpaces().data?.length ?? 0) > 1;
  const [adding, setAdding] = useState(false);
  const items = navOf(space, friendsOn);
  const item = items.find((i) => path === i.href || path.startsWith(i.under));
  // A document's page names itself.
  usePageTitle(path.startsWith(`${space.base}/documents/`) ? undefined : item && t(item.label));
  usePageFocus(path);
  return (
    <AppShell
      nav={[
        {
          items: items
            .filter((i) => i.href !== "/admin" || isAdmin(me))
            .map((i) => ({
              href: i.href, icon: i.icon, label: t(i.label), current: path === i.href, active: i === item,
              tab: i.tab,
              ...(i.label === "nav.toSort" && toSort > 0 && { badge: toSort, badgeLabel: t("documents.toSortCount", { count: toSort }) }),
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
        <>
          <SidebarBrand
            logo={<img src="/icon.svg" alt="" className="rounded-[27%] dark:ring-1 dark:ring-white/25" />}
            name="kipitdocs"
            version={__APP_VERSION__}
          />
          {(friendsOn || shares) && <Switcher onNew={() => setAdding(true)} />}
        </>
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
          {space.gone ? <Navigate to="/" replace /> : <Outlet />}
        </SocialProvider>
      </div>
      {/* A link opens its page at the top; back and forward, where it was left. */}
      <ScrollRestoration />
      <NewSpace open={adding} onOpenChange={setAdding} />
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
