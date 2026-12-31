import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Ellipsis, UserPlus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@kipit-labs/kipitidy/dropdown-menu";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PersonRow } from "@kipit-labs/kipitidy/person-row";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kipit-labs/kipitidy/select";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { TopBar } from "@/features/layout/TopBar";
import { api, pictureOf, type SpaceRole } from "@/lib/api";
import { useFriendsOn, useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";

import { AddFriend } from "./PeopleList";
import { useSpace } from "./useSpace";

const roles = ["owner", "editor", "viewer"] as const;

/** A shared space's members and what each may do there, which its owners change. */
export function Members() {
  const { t } = useTranslation();
  const client = useQueryClient();
  const me = useMe();
  const friendsOn = useFriendsOn();
  const { id, base, space, owns } = useSpace();
  const [adding, setAdding] = useState(false);
  const members = useQuery({ queryKey: ["spaces", id, "members"], queryFn: () => api.members(id) });
  const onSettled = () => client.invalidateQueries({ queryKey: ["spaces"] });
  const put = useMutation({
    mutationFn: ({ user, role }: { user: string; role: SpaceRole }) => api.putMember(id, user, role),
    onSuccess: () => setAdding(false),
    onSettled,
  });
  const remove = useMutation({ mutationFn: (user: string) => api.removeMember(id, user), onSettled });
  const busy = put.isPending || remove.isPending;
  return (
    <>
      <TopBar
        crumbs={[{ label: space?.name, link: <Link to={base} /> }, { label: t("nav.members") }]}
        actions={
          owns &&
          friendsOn &&
          members.data && (
            <ResponsiveSheet open={adding} onOpenChange={setAdding}>
              <ResponsiveSheetTrigger asChild>
                <Button>
                  <UserPlus data-icon="inline-start" />
                  {t("spaces.addSomeone")}
                </Button>
              </ResponsiveSheetTrigger>
              <ResponsiveSheetContent closeLabel={t("documents.cancel")}>
                <ResponsiveSheetHeader>
                  <ResponsiveSheetTitle>{t("spaces.addSomeone")}</ResponsiveSheetTitle>
                  <ResponsiveSheetDescription>{t("spaces.addHint")}</ResponsiveSheetDescription>
                </ResponsiveSheetHeader>
                <div className="px-4 pb-4">
                  <AddFriend
                    label={t("spaces.add")}
                    taken={members.data}
                    busy={put.isPending}
                    onAdd={(user) => put.mutate({ user, role: "editor" })}
                    allTaken={t("spaces.allIn")}
                  />
                </div>
              </ResponsiveSheetContent>
            </ResponsiveSheet>
          )
        }
      />
      <PageBody className="max-w-3xl">
        {members.isPending ? (
          <Loading />
        ) : members.isError ? (
          <p role="alert">{errorMessage(members.error)}</p>
        ) : (
          <SettingsGroup title={t("nav.members")} description={t("spaces.membersHint")}>
            <ul aria-label={t("nav.members")} className="divide-y">
              {members.data.map(({ user, role }) => (
                <li key={user.id} className="py-2.5 first:pt-0 last:pb-0">
                  <PersonRow
                    person={user.id === me.id ? { ...user, name: t("spaces.nameYou", { name: user.name }) } : user}
                    src={pictureOf(user)}
                    action={
                      owns ? (
                        <span className="flex items-center gap-1">
                          <Select value={role} onValueChange={(v) => put.mutate({ user: user.id, role: v as SpaceRole })} disabled={busy}>
                            <SelectTrigger size="sm" aria-label={t("shares.roleOf", { name: user.name })}>
                              <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                              {roles.map((r) => (
                                <SelectItem key={r} value={r}>
                                  {t(`spaces.${r}`)}
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>
                          <DropdownMenu>
                            <DropdownMenuTrigger asChild>
                              <Button
                                variant="ghost"
                                size="icon-sm"
                                className={user.id === me.id ? "invisible" : undefined} // one leaves from the settings
                                aria-label={t("spaces.actions", { name: user.name })}
                                disabled={busy}
                              >
                                <Ellipsis />
                              </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end">
                              <DropdownMenuItem variant="destructive" onSelect={() => remove.mutate(user.id)}>
                                {t("spaces.remove")}
                              </DropdownMenuItem>
                            </DropdownMenuContent>
                          </DropdownMenu>
                        </span>
                      ) : (
                        <span className="text-muted-foreground">{t(`spaces.${role}`)}</span>
                      )
                    }
                  />
                </li>
              ))}
            </ul>
          </SettingsGroup>
        )}
      </PageBody>
    </>
  );
}
