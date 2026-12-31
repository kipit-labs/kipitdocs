import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";
import { SettingRow, SettingsGroup } from "@kipit-labs/kipitidy/settings-group";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { TopBar } from "@/features/layout/TopBar";
import { api } from "@/lib/api";
import { useFriendsOn, useMe } from "@/lib/auth";

import { useSpace } from "./useSpace";

/** A shared space's name, leaving it, and deleting it for its owners. */
export function SpaceSettings() {
  const { t } = useTranslation();
  const client = useQueryClient();
  const navigate = useNavigate();
  const me = useMe();
  const connectable = useFriendsOn();
  const { id, base, space, owns } = useSpace();
  const members = useQuery({ queryKey: ["spaces", id, "members"], queryFn: () => api.members(id) }).data;
  const out = {
    onSuccess: () => navigate("/", { replace: true }),
    onSettled: () => client.invalidateQueries({ queryKey: ["spaces"] }),
  };
  const leave = useMutation({ mutationFn: () => api.removeMember(id, me.id), ...out });
  const destroy = useMutation({ mutationFn: () => api.deleteSpace(id), ...out });
  const connect = useMutation({ mutationFn: () => api.connectSpace(id), onSettled: out.onSettled });
  // Alone, leaving would delete it: that says so.
  const mayLeave = !!members && members.length > 1;
  return (
    <>
      <TopBar crumbs={[{ label: space?.name, link: <Link to={base} /> }, { label: t("nav.settings") }]} />
      <PageBody className="max-w-3xl space-y-8">
        {!space ? (
          <Loading />
        ) : (
          <>
            <SettingsGroup>
              <SettingRow label={t("spaces.name")} value={space.name}>
                {owns && <Rename id={id} name={space.name} />}
              </SettingRow>
              {space.linked && <SettingRow label={t("spaces.linked")} hint={t("spaces.linkedHint")} />}
              {!space.linked && connectable && owns && (
                <SettingRow label={t("spaces.linked")} hint={t("spaces.connectHint")}>
                  <ConfirmDialog
                    trigger={
                      <Button variant="outline" loading={connect.isPending}>
                        {t("spaces.connect")}
                      </Button>
                    }
                    title={t("spaces.connectTitle", { name: space.name })}
                    description={t("spaces.connectHint")}
                    confirmLabel={t("spaces.connect")}
                    cancelLabel={t("documents.cancel")}
                    onConfirm={() => connect.mutate()}
                  />
                </SettingRow>
              )}
            </SettingsGroup>
            {(mayLeave || owns) && (
              <SettingsGroup>
                {mayLeave && (
                  <SettingRow label={t("spaces.leave")} hint={t("spaces.leaveHint")}>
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
                      onConfirm={() => leave.mutate()}
                    />
                  </SettingRow>
                )}
                {owns && (
                  <SettingRow label={t("spaces.deleteLabel")} hint={t(space.linked ? "spaces.deleteLinkedShort" : "spaces.deleteShort")}>
                    <ConfirmDialog
                      trigger={
                        <Button variant="destructive" loading={destroy.isPending}>
                          {t("spaces.delete")}
                        </Button>
                      }
                      title={t("spaces.deleteTitle", { name: space.name })}
                      description={t(space.linked ? "spaces.deleteLinkedHint" : "spaces.deleteHint")}
                      confirmLabel={t("spaces.delete")}
                      cancelLabel={t("documents.cancel")}
                      typeToConfirm={space.name}
                      typeToConfirmLabel={t("spaces.typeName", { name: space.name })}
                      onConfirm={() => destroy.mutate()}
                    />
                  </SettingRow>
                )}
              </SettingsGroup>
            )}
          </>
        )}
      </PageBody>
    </>
  );
}

function Rename({ id, name }: { id: string; name: string }) {
  const { t } = useTranslation();
  const client = useQueryClient();
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState(name);
  const rename = useMutation({
    mutationFn: () => api.renameSpace(id, typed),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ["spaces"] });
      setOpen(false);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    rename.mutate();
  };
  return (
    <ResponsiveSheet
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) setTyped(name);
      }}
    >
      <ResponsiveSheetTrigger asChild>
        <Button variant="outline">{t("spaces.change")}</Button>
      </ResponsiveSheetTrigger>
      <ResponsiveSheetContent closeLabel={t("documents.cancel")} aria-describedby={undefined}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("spaces.rename")}</ResponsiveSheetTitle>
        </ResponsiveSheetHeader>
        <form onSubmit={submit}>
          <div className="px-4 pb-4">
            <FloatingInput label={t("spaces.name")} required autoFocus maxLength={60} value={typed} onChange={(e) => setTyped(e.target.value)} />
          </div>
          <ResponsiveSheetFooter>
            <Button type="submit" loading={rename.isPending}>
              {t("spaces.save")}
            </Button>
          </ResponsiveSheetFooter>
        </form>
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}
