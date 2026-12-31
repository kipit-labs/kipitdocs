import { Plus, User, Users } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { DropdownMenuItem, DropdownMenuSeparator } from "@kipit-labs/kipitidy/dropdown-menu";
import { useSidebar } from "@kipit-labs/kipitidy/sidebar";
import { SidebarSwitcher } from "@kipit-labs/kipitidy/sidebar-switcher";

import type { Space } from "@/lib/api";

import { useSpace, useSpaces } from "./useSpace";

/** Which space the app is in, and the way to the others: under the brand in the sidebar, at the top of More on phones.
 * onNew opens New space, kept out of the More sheet, which goes as it opens. */
export function Switcher({ onNew }: { onNew: () => void }) {
  const { t } = useTranslation();
  const query = useSpaces();
  const current = useSpace().space;
  const { setOpenMobile } = useSidebar();
  const name = (s?: Space) => (!s ? "" : s.personal ? t("spaces.personal") : s.name);
  return (
    <SidebarSwitcher
      icon={!current || current.personal ? User : Users}
      name={name(current)}
      label={t("spaces.switch", { name: name(current) })}
      // Someone may have added the person to a space meanwhile: opened, it asks again.
      onOpenChange={(open) => open && void query.refetch()}
    >
      {query.data?.filter((s) => !s.waiting || s === current).map((s) => (
        <DropdownMenuItem key={s.id} asChild onSelect={() => setOpenMobile(false)}>
          <Link to={s.personal ? "/" : `/spaces/${s.id}`} aria-current={s.id === current?.id ? "page" : undefined}>
            {s.personal ? <User aria-hidden /> : <Users aria-hidden />}
            <span className="min-w-0 flex-1 truncate">{name(s)}</span>
            {!s.personal && <span className="text-xs text-muted-foreground">{t(`spaces.${s.role}`)}</span>}
          </Link>
        </DropdownMenuItem>
      ))}
      <DropdownMenuSeparator />
      <DropdownMenuItem
        onSelect={() => {
          setOpenMobile(false);
          onNew();
        }}
      >
        <Plus aria-hidden />
        {t("spaces.new")}
      </DropdownMenuItem>
    </SidebarSwitcher>
  );
}
