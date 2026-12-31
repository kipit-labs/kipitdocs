import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Tags, Trash2 } from "lucide-react";
import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";
import { SettingsGroup } from "@kipit-labs/kipitidy/settings-group";
import { TagChip } from "@kipit-labs/kipitidy/tag-chips";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { TopBar } from "@/features/layout/TopBar";
import { useSpace } from "@/features/spaces/useSpace";
import { api, type TagRule } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

import { colorOf } from "./format";

/** The rules that tag documents as they are read. */
export function TagRules() {
  const { t } = useTranslation();
  const { id: space } = useSpace();
  const rules = useQuery({ queryKey: ["documents", "rules", space], queryFn: () => api.tagRules(space) });
  return (
    <>
      <TopBar crumbs={[{ label: t("nav.tagRules") }]} actions={<NewRule />} />
      <PageBody className="max-w-3xl">
        {rules.isPending ? (
          <Loading />
        ) : rules.isError ? (
          <p role="alert">{errorMessage(rules.error)}</p>
        ) : rules.data.length === 0 ? (
          <EmptyState icon={Tags} title={t("rules.empty")} description={t("rules.about")} />
        ) : (
          <SettingsGroup description={t("rules.about")}>
            <ul aria-label={t("nav.tagRules")} className="divide-y">
              {rules.data.map((r) => (
                <Rule key={r.id} rule={r} />
              ))}
            </ul>
          </SettingsGroup>
        )}
      </PageBody>
    </>
  );
}

function NewRule() {
  const { t } = useTranslation();
  const client = useQueryClient();
  const { id: space } = useSpace();
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const [tag, setTag] = useState("");
  const tags = useQuery({ queryKey: ["documents", "tags", space], queryFn: () => api.tags(space) }).data ?? [];
  const add = useMutation({
    mutationFn: () => api.addTagRule(space, text, tag),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ["documents", "rules"] });
      setOpen(false);
      setText("");
      setTag("");
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate();
  };
  return (
    <ResponsiveSheet open={open} onOpenChange={setOpen}>
      <ResponsiveSheetTrigger asChild>
        <Button>
          <Plus data-icon="inline-start" />
          {t("rules.new")}
        </Button>
      </ResponsiveSheetTrigger>
      <ResponsiveSheetContent closeLabel={t("documents.cancel")}>
        <ResponsiveSheetHeader>
          <ResponsiveSheetTitle>{t("rules.new")}</ResponsiveSheetTitle>
          <ResponsiveSheetDescription>{t("rules.hint")}</ResponsiveSheetDescription>
        </ResponsiveSheetHeader>
        <form onSubmit={submit}>
          <div className="space-y-4 px-4 pb-4">
            <FloatingInput
              label={t("rules.text")}
              placeholder={t("rules.example")}
              required
              autoFocus
              maxLength={100}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
            <FloatingInput label={t("rules.tag")} required maxLength={40} list="known-tags" value={tag} onChange={(e) => setTag(e.target.value)} />
            <datalist id="known-tags">
              {tags.map((o) => (
                <option key={o.name} value={o.name} />
              ))}
            </datalist>
          </div>
          <ResponsiveSheetFooter>
            <Button type="submit" loading={add.isPending}>
              {t("rules.add")}
            </Button>
          </ResponsiveSheetFooter>
        </form>
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

function Rule({ rule }: { rule: TagRule }) {
  const { t } = useTranslation();
  const client = useQueryClient();
  const { id: space } = useSpace();
  const onSuccess = () => client.invalidateQueries({ queryKey: ["documents"] });
  const apply = useMutation({ mutationFn: () => api.applyTagRule(space, rule.id), onSuccess });
  const remove = useMutation({ mutationFn: () => api.deleteTagRule(space, rule.id), onSuccess });
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-2 py-2.5 first:pt-0 last:pb-0">
      <span className="min-w-0 font-medium wrap-anywhere">{t("rules.quoted", { text: rule.text })}</span>
      <span aria-hidden className="text-muted-foreground">
        →
      </span>
      <TagChip name={rule.tag} color={colorOf(rule.tag)} />
      <span className="ml-auto flex items-center gap-2">
        {rule.missing > 0 && (
          <Button variant="outline" size="sm" loading={apply.isPending} onClick={() => apply.mutate()}>
            {t("rules.apply", { count: rule.missing })}
          </Button>
        )}
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t("rules.delete", { text: rule.text })}
          loading={remove.isPending}
          onClick={() => remove.mutate()}
        >
          <Trash2 aria-hidden />
        </Button>
      </span>
    </li>
  );
}
