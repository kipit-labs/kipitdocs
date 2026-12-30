import { X } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Combobox } from "@kipit-labs/kipitidy/combobox";
import { TagChip } from "@kipit-labs/kipitidy/tag-chips";

import { colorOf } from "./format";

/** A document's tags as chips, with a field that suggests the known ones and takes new ones. onChange takes what to do to
 * the tags, not the new ones: those shown may be a change behind. */
export function TagField({
  tags,
  known,
  onChange,
}: {
  tags: string[];
  known: string[];
  onChange: (change: (tags: string[]) => string[]) => void;
}) {
  const { t } = useTranslation();
  const [round, setRound] = useState(0);
  const add = (tag: string) => {
    const name = tag.trim();
    if (name) onChange((now) => (now.some((o) => o.toLowerCase() === name.toLowerCase()) ? now : [...now, name]));
  };
  return (
    <div role="group" aria-label={t("documents.tags")} className="rounded-xl border px-4 pt-2 pb-1 focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/30">
      <span className="text-xs text-muted-foreground" aria-hidden>
        {t("documents.tags")}
      </span>
      <div className="flex flex-wrap items-center gap-1.5">
        {tags.map((tag) => (
          <TagChip key={tag} name={tag} color={colorOf(tag)} className="py-1">
            <button
              type="button"
              aria-label={t("documents.removeTag", { tag })}
              onClick={() => onChange((now) => now.filter((o) => o !== tag))}
              className="-my-1 -mr-1.5 rounded-sm p-1.5 opacity-70 outline-none hover:opacity-100 focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-ring"
            >
              <X className="size-3" aria-hidden />
            </button>
          </TagChip>
        ))}
        <div
          className="min-w-32 flex-1"
          // What was typed and not picked is a tag too.
          onBlur={(e) => {
            const typed = (e.target as unknown as HTMLInputElement).value;
            if (!typed) return;
            add(typed);
            setRound(round + 1);
          }}
        >
          <Combobox
            key={round}
            label={t("documents.newTag")}
            placeholder={t("documents.newTag")}
            options={known.filter((o) => !tags.includes(o)).map((o) => ({ value: o, label: o }))}
            create={(name) => t("documents.createTag", { name })}
            onPick={add}
            onBackspace={() => tags.length > 0 && onChange((now) => now.slice(0, -1))}
          />
        </div>
      </div>
    </div>
  );
}
