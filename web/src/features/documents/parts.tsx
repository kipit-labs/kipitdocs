import { FileText, Image } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kipit-labs/kipitidy/badge";

import { type Doc, thumbURL } from "@/lib/api";

import { matches } from "./format";

/** The top of a document's first page, or what kind of file it is without one, or when it can't be had: its bucket down,
 * say. Fills what it is put in. */
export function Preview({ doc }: { doc: Doc }) {
  const [failed, setFailed] = useState(false);
  const Icon = doc.type === "application/pdf" ? FileText : Image;
  return doc.thumb && !failed ? (
    <img src={thumbURL(doc.id)} alt="" loading="lazy" className="size-full object-cover object-top" onError={() => setFailed(true)} />
  ) : (
    <Icon className="size-5" aria-hidden />
  );
}

/** A document's Preview, framed, for a row. */
export function Thumb({ doc, className }: { doc: Doc; className?: string }) {
  return (
    <span className={`flex shrink-0 items-center justify-center overflow-hidden rounded-md border bg-muted text-muted-foreground ${className}`}>
      <Preview doc={doc} />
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
