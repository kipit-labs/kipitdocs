import { useSignOut } from "@kipit-labs/accounts";
import { Files, FolderSymlink, Inbox, LogOut, ScrollText, Settings, ShieldCheck, Tags, Trash2, UserPlus, UserRound, Users, type LucideIcon } from "lucide-react";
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

/** A nav entry, current on its page and active on the pages under it too; `tab: false` ones are under More on phones. */
type Item = { href: string; icon: LucideIcon; label: string; under?: string; tab?: boolean };

/** The nav: the everyday pages, then what sets up the space the app is in, then the admin's, each group folding under its
 * label. A viewer's space goes without what changes it. */
const navOf = ({ base, canEdit }: { base: string; canEdit: boolean }, friends: boolean, admin: boolean): { label?: string; items: Item[] }[] => [
  {
    items: [
      { href: base || "/", icon: Files, label: "nav.documents", under: `${base}/documents/` },
      ...(canEdit ? [{ href: `${base}/to-sort`, icon: Inbox, label: "nav.toSort" }] : []),
      ...(!base && friends ? [{ href: "/shared", icon: FolderSymlink, label: "nav.shared" }] : []),
      ...(friends ? [{ href: "/friends", icon: UserPlus, label: "nav.friends", under: "/friends/", tab: false }] : []),
    ],
  },
  ...(canEdit
    ? [
        {
          label: "nav.organize",
          items: [
            { href: `${base}/tag-rules`, icon: Tags, label: "nav.tagRules", tab: false },
            { href: `${base}/trash`, icon: Trash2, label: "nav.trash", tab: false },
          ],
        },
      ]
    : []),
  ...(base
    ? [
        {
          label: "nav.space",
          items: [
            { href: `${base}/members`, icon: Users, label: "nav.members", tab: false },
            { href: `${base}/settings`, icon: Settings, label: "nav.settings", tab: false },
          ],
        },
      ]
    : []),
  ...(admin
    ? [
        {
          label: "nav.admin",
          items: [
            { href: "/admin", icon: ShieldCheck, label: "nav.people", tab: false },
            { href: "/admin/audit", icon: ScrollText, label: "nav.audit", tab: false },
          ],
        },
      ]
    : []),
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
  const groups = navOf(space, friendsOn, isAdmin(me));
  const item = groups.flatMap((g) => g.items).find((i) => path === i.href || (i.under && path.startsWith(i.under)));
  // The account is under the person's name.
  const title = path === "/settings" ? "nav.account" : item?.label;
  // A document's page names itself.
  usePageTitle(path.startsWith(`${space.base}/documents/`) || !title ? undefined : t(title));
  usePageFocus(path);
  return (
    <AppShell
      nav={groups.map((g) => ({
        ...(g.label && { label: t(g.label), fold: true }),
        items: g.items.map((i) => ({
          href: i.href, icon: i.icon, label: t(i.label), current: path === i.href, active: i === item,
          tab: i.tab,
          ...(i.label === "nav.toSort" && toSort > 0 && { badge: toSort, badgeLabel: t("documents.toSortCount", { count: toSort }) }),
          ...(i.href === "/friends" && requests > 0 && { badge: requests, badgeLabel: t("friends.requests", { count: requests }) }),
        })),
      }))}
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
