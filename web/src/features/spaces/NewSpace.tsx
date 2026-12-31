import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Users } from "lucide-react";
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

import { useSpaces } from "./useSpace";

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
        <Waiting close={() => onOpenChange(false)} />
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

/** The spaces made in other apps and not used here yet: picking one uses it, rather than making a second. */
function Waiting({ close }: { close: () => void }) {
  const { t } = useTranslation();
  const client = useQueryClient();
  const navigate = useNavigate();
  const spaces = useSpaces().data?.filter((s) => s.waiting && s.role !== "viewer") ?? [];
  const use = useMutation({
    mutationFn: api.startSpace,
    onSuccess: async (_, id) => {
      await client.invalidateQueries({ queryKey: ["spaces"] });
      close();
      await navigate(`/spaces/${id}`);
    },
  });
  if (spaces.length === 0) return null;
  return (
    <section aria-labelledby="waiting" className="space-y-2 px-4 pb-2">
      <h3 id="waiting" className="text-sm font-medium">
        {t("spaces.waiting")}
      </h3>
      <p className="text-sm text-muted-foreground">{t("spaces.waitingHint")}</p>
      <ul aria-labelledby="waiting" className="divide-y rounded-lg border">
        {spaces.map((s) => (
          <li key={s.id} className="flex items-center gap-3 px-3 py-2">
            <Users aria-hidden className="size-4 shrink-0" />
            <span className="min-w-0 flex-1 truncate">{s.name}</span>
            <Button
              type="button"
              size="sm"
              variant="outline"
              aria-label={t("spaces.use", { name: s.name })}
              disabled={use.isPending}
              onClick={() => use.mutate(s.id)}
            >
              {t("spaces.useIt")}
            </Button>
          </li>
        ))}
      </ul>
    </section>
  );
}
