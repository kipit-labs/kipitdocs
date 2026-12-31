import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Section } from "@kipit-labs/kipitidy/section";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { TopBar } from "@/features/layout/TopBar";
import { api, type SpaceRole } from "@/lib/api";
import { useFriendsOn, useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";

import { AddFriend, PeopleList } from "./PeopleList";
import { useSpace } from "./useSpace";

const roles = ["owner", "editor", "viewer"] as const;

/** A shared space's members and what each may do there; its owners run it, and anyone leaves it. */
export function Members() {
  const { t } = useTranslation();
  const client = useQueryClient();
  const navigate = useNavigate();
  const me = useMe();
  const friendsOn = useFriendsOn();
  const { id, space, owns } = useSpace();
  const [name, setName] = useState<string>();
  const members = useQuery({ queryKey: ["spaces", id, "members"], queryFn: () => api.members(id) });
  const onSettled = () => client.invalidateQueries({ queryKey: ["spaces"] });
  const rename = useMutation({ mutationFn: (name: string) => api.renameSpace(id, name), onSettled });
  const put = useMutation({ mutationFn: ({ user, role }: { user: string; role: SpaceRole }) => api.putMember(id, user, role), onSettled });
  const remove = useMutation({ mutationFn: (user: string) => api.removeMember(id, user), onSettled });
  const out = { onSuccess: () => navigate("/", { replace: true }), onSettled };
  const leave = useMutation({ mutationFn: () => api.removeMember(id, me.id), ...out });
  const destroy = useMutation({ mutationFn: () => api.deleteSpace(id), ...out });
  const saveName = () => {
    const typed = name?.trim();
    if (typed && typed !== space?.name) rename.mutate(typed);
    setName(undefined);
  };
  const crumbs = [{ label: t("nav.members") }];
  if (!space || members.isPending)
    return (
      <>
        <TopBar crumbs={crumbs} />
        <Loading />
      </>
    );
  return (
    <>
      <TopBar crumbs={crumbs} />
      <PageBody className="max-w-3xl">
        {owns && (
          <Section title={t("spaces.space")}>
            <FloatingInput
              label={t("spaces.name")}
              maxLength={60}
              value={name ?? space.name}
              onChange={(e) => setName(e.target.value)}
              onBlur={saveName}
              onKeyDown={(e) => e.key === "Enter" && saveName()}
            />
          </Section>
        )}
        <Section title={t("nav.members")} description={t("spaces.membersHint")}>
          {members.isError ? (
            <p role="alert">{errorMessage(members.error)}</p>
          ) : (
            <div className="space-y-4">
              <PeopleList
                label={t("nav.members")}
                people={members.data}
                roles={roles}
                busy={put.isPending || remove.isPending}
                me={me.id}
                onPut={owns ? (user, role) => put.mutate({ user, role }) : undefined}
                onRemove={remove.mutate}
                removeLabel={(name) => t("spaces.remove", { name })}
              />
              {owns && friendsOn && (
                <AddFriend label={t("spaces.add")} taken={members.data} busy={put.isPending} onAdd={(user) => put.mutate({ user, role: "editor" })} />
              )}
            </div>
          )}
        </Section>
        <div className="flex flex-wrap justify-end gap-2">
          {/* Alone, leaving would delete it: that says so. */}
          {members.data && members.data.length > 1 && (
            <ConfirmDialog
              trigger={
                <Button variant="outline" loading={leave.isPending}>
                  {t("spaces.leave")}
                </Button>
              }
              title={t("spaces.leaveTitle", { name: space.name })}
              description={t("spaces.leaveHint")}
              confirmLabel={t("spaces.leave")}
              cancelLabel={t("documents.cancel")}
              destructive
              onConfirm={() => leave.mutate()}
            />
          )}
          {owns && (
            <ConfirmDialog
              trigger={
                <Button variant="destructive" loading={destroy.isPending}>
                  {t("spaces.delete")}
                </Button>
              }
              title={t("spaces.deleteTitle", { name: space.name })}
              description={t("spaces.deleteHint")}
              confirmLabel={t("spaces.delete")}
              cancelLabel={t("documents.cancel")}
              destructive
              typeToConfirm={space.name}
              typeToConfirmLabel={t("spaces.typeName", { name: space.name })}
              onConfirm={() => destroy.mutate()}
            />
          )}
        </div>
      </PageBody>
    </>
  );
}
