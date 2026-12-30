import { FileText, Image } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kipit-labs/kipitidy/badge";

import { type Doc, thumbURL } from "@/lib/api";

import { matches } from "./format";

/** The top of a document's first page, or what kind of file it is without one. */
export function Thumb({ doc, className }: { doc: Doc; className?: string }) {
  const Icon = doc.type === "application/pdf" ? FileText : Image;
  return (
    <span className={`flex shrink-0 items-center justify-center overflow-hidden rounded-md border bg-muted text-muted-foreground ${className}`}>
      {doc.thumb ? (
        <img src={thumbURL(doc.id)} alt="" loading="lazy" className="size-full object-cover object-top" />
      ) : (
        <Icon className="size-5" aria-hidden />
      )}
    </span>
  );
}

/** Says a document isn't searchable: not read yet, or not readable. */
export function StatusBadge({ doc }: { doc: Doc }) {
  const { t } = useTranslation();
  if (doc.status === "read") return null;
  return <Badge variant={doc.status === "failed" ? "warning" : "secondary"}>{t(`documents.${doc.status}`)}</Badge>;
}

/** Where a search matched in the text, its matches marked. */
export function Snippet({ text, className }: { text?: string; className?: string }) {
  if (!text) return null;
  return (
    <span className={className}>
      {matches(text).map(([part, match], i) =>
        match ? (
          <mark key={i} className="rounded-sm bg-primary/20 text-foreground">
            {part}
          </mark>
        ) : (
          part
        ),
      )}
    </span>
  );
}
