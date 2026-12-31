import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
} from "@kipit-labs/kipitidy/responsive-sheet";

import { api } from "@/lib/api";

/** Names a new shared space, then goes to its members, to add some. */
export function NewSpace({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation();
  const client = useQueryClient();
  const navigate = useNavigate();
  const [name, setName] = useState("");
  const create = useMutation({
    mutationFn: () => api.createSpace(name),
    onSuccess: async (space) => {
      await client.invalidateQueries({ queryKey: ["spaces"] });
      setName("");
      onOpenChange(false);
      await navigate(`/spaces/${space.id}/members`);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };
  return (
    <ResponsiveSheet open={open} onOpenChange={onOpenChange}>
      <ResponsiveSheetContent closeLabel={t("documents.cancel")}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("spaces.new")}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription>{t("spaces.newHint")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        <form onSubmit={submit} className="space-y-4 p-4">
          <FloatingInput label={t("spaces.name")} required maxLength={60} value={name} onChange={(e) => setName(e.target.value)} />
          <Button type="submit" className="w-full" loading={create.isPending}>
            {t("spaces.create")}
          </Button>
        </form>
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}
