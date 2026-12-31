import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { toast } from "sonner";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { Section } from "@kipit-labs/kipitidy/section";

import { useSpaces } from "@/features/spaces/useSpace";
import { api, type Doc, type Space } from "@/lib/api";
import { useMe } from "@/lib/auth";

/** Moves a document to another space, once told who gets to see it, or who no longer does. */
export function MoveTo({ doc }: { doc: Doc }) {
  const { t, i18n } = useTranslation();
  const client = useQueryClient();
  const navigate = useNavigate();
  const me = useMe();
  const spaces = useSpaces().data ?? [];
  const [to, setTo] = useState<Space>();
  const target = to && !to.personal ? to.id : "";
  const members = useQuery({ queryKey: ["spaces", target, "members"], queryFn: () => api.members(target), enabled: !!target }).data;
  const others = members?.filter((m) => m.user.id !== me.id).map((m) => m.user.name) ?? [];
  const nameOf = (s: Space) => (s.personal ? t("spaces.personal") : s.name);
  const move = useMutation({
    mutationFn: (s: Space) => api.moveDocument(doc.id, s.personal ? "" : s.id),
    onSuccess: async (_, s) => {
      await navigate(`${s.personal ? "" : `/spaces/${s.id}`}/documents/${doc.id}`, { replace: true });
      void client.invalidateQueries({ queryKey: ["documents"] });
      toast(t("spaces.moved", { name: nameOf(s) }));
    },
  });
  const left = spaces.filter((s) => (doc.space ? s.id !== doc.space.id : !s.personal) && s.role !== "viewer" && !s.waiting);
  if (left.length === 0) return null;
  const loses = doc.space && t("spaces.moveOut", { name: doc.space.name });
  const sees =
    target &&
    (others.length > 0
      ? t("spaces.moveIn", { names: new Intl.ListFormat(i18n.language).format(others) })
      : t("spaces.moveInAlone"));
  return (
    <Section title={t("spaces.space")}>
      <FloatingSelect
        label={t("spaces.moveTo")}
        value=""
        onValueChange={(id) => setTo(left.find((s) => s.id === id))}
        options={left.map((s) => ({ value: s.id, label: nameOf(s) }))}
        loading={move.isPending}
        disabled={move.isPending}
      />
      {to && (to.personal || members) && (
        <ConfirmDialog
          open
          onOpenChange={(open) => !open && setTo(undefined)}
          title={t("spaces.moveTitle", { title: doc.title, name: nameOf(to) })}
          description={[sees, !doc.space && t("spaces.moveUnshares"), loses].filter(Boolean).join(" ")}
          confirmLabel={t("spaces.move")}
          cancelLabel={t("documents.cancel")}
          onConfirm={() => move.mutate(to)}
        />
      )}
    </Section>
  );
}
