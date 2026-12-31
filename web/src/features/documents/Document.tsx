import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, ExternalLink, FileX, Trash2, Undo2 } from "lucide-react";
import { type ReactNode, useState } from "react";
import { enGB, fr } from "react-day-picker/locale";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";
import { Link, useLocation, useNavigate, useParams } from "react-router";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { DateField } from "@kipit-labs/kipitidy/date-field";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { formatBytes } from "@kipit-labs/kipitidy/file-picker";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { Section } from "@kipit-labs/kipitidy/section";
import { TagChips } from "@kipit-labs/kipitidy/tag-chips";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";
import { useIsMobile } from "@kipit-labs/kipitidy/use-mobile";

import { DemoFrame } from "@/demo/DemoFrame";
import { TopBar } from "@/features/layout/TopBar";
import { useFriendsOn } from "@/lib/auth";
import { api, ApiError, type Doc, type DocEdit, fileURL } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

import { colorOf, formatDate } from "./format";
import { StatusBadge } from "./parts";
import { Sharing } from "./Sharing";
import { MoveTo } from "./MoveTo";
import { TagField } from "./TagField";
import { type From, titles, useRestore } from "./trash";

const READING_MS = 2000;
const Frame = import.meta.env.MODE === "demo" ? DemoFrame : "iframe";

/** One document: its file, what it is called, dated and tagged, and the text read in it. */
export function Document() {
  const { t } = useTranslation();
  const { id = "" } = useParams();
  const doc = useQuery({
    queryKey: ["documents", "one", id],
    queryFn: () => api.document(id),
    refetchInterval: (q) => q.state.data?.status === "waiting" && READING_MS,
  });
  usePageTitle(doc.data?.title);
  if (doc.data) return <Shown key={id} doc={doc.data} />;
  // No bar yet: the page's focus goes to its heading, and would be lost with a temporary one.
  if (doc.isPending) return <Loading className="py-16" />;
  const problem = doc.error instanceof ApiError && doc.error.status === 404 ? t("documents.gone") : errorMessage(doc.error);
  return (
    <>
      <TopBar crumbs={[{ label: t("nav.documents"), link: <Link to="/" /> }, { label: problem }]} />
      <PageBody>
        <EmptyState
          icon={FileX}
          title={problem}
          action={
            <Button asChild variant="outline">
              <Link to="/">{t("documents.back")}</Link>
            </Button>
          }
        />
      </PageBody>
    </>
  );
}

function Shown({ doc }: { doc: Doc }) {
  const { t, i18n } = useTranslation();
  const phone = useIsMobile();
  const client = useQueryClient();
  const navigate = useNavigate();
  const file = fileURL(doc.id);
  const from = useLocation().state as From | null;
  const friendsOn = useFriendsOn();
  const view = from?.view ?? (doc.shared ? "shared" : "");
  const base = doc.space ? `/spaces/${doc.space.id}` : "";
  const back = `${base}/${view}`;
  const role = doc.shared?.role ?? doc.space?.role ?? "owner";
  // A friend's stays theirs to delete, whatever the role.
  const deletes = !doc.shared && role !== "viewer";
  // Going through what is to sort, the document after this one.
  const at = from?.view === "to-sort" ? from.ids.indexOf(doc.id) : -1;
  const next = at >= 0 ? from?.ids[at + 1] : undefined;
  const goOn = () => (next ? navigate(`${base}/documents/${next}`, { state: from, replace: true }) : navigate(back, { replace: true }));
  const restore = useRestore();
  const trash = useMutation({
    mutationFn: () => api.trashDocument(doc.id),
    onSuccess: async () => {
      await goOn();
      void client.invalidateQueries({ queryKey: ["documents"] });
      toast(t("documents.trashed", { title: doc.title }), { action: { label: t("documents.undo"), onClick: () => restore.mutate(doc.id) } });
    },
  });
  const remove = useMutation({
    mutationFn: () => api.deleteTrashed(doc.id),
    onSuccess: async () => {
      await navigate(`${base}/trash`, { replace: true });
      client.removeQueries({ queryKey: ["documents", "one", doc.id] });
      void client.invalidateQueries({ queryKey: ["documents"] });
    },
  });
  const leave = useMutation({
    mutationFn: () => api.editDocument(doc.id, { sorted: true }),
    onSuccess: async () => {
      await goOn();
      void client.invalidateQueries({ queryKey: ["documents"] });
    },
  });
  const readAgain = useMutation({
    mutationFn: () => api.readAgain(doc.id),
    onSuccess: () => client.invalidateQueries({ queryKey: ["documents"] }),
  });
  const extension = { "application/pdf": "pdf", "image/jpeg": "jpg", "image/png": "png" }[doc.type];
  return (
    <>
      <TopBar
        crumbs={[{ label: t(titles[view]), link: <Link to={back} /> }, { label: doc.title }]}
        actions={
          <>
            <Button asChild variant="outline" size="sm">
              <a href={file} target="_blank" rel="noreferrer">
                <ExternalLink aria-hidden />
                {t("documents.open")}
              </a>
            </Button>
            <Button asChild variant="outline" size="sm">
              <a href={file} download={`${doc.title}.${extension}`} aria-label={t("documents.download")}>
                <Download aria-hidden />
                <span className="max-md:hidden">{t("documents.download")}</span>
              </a>
            </Button>
          </>
        }
      />
      <PageBody>
        {doc.deletedAt ? (
          <Bar text={t("documents.inTrash")}>
            {deletes && <Button variant="outline" size="sm" loading={restore.isPending} onClick={() => restore.mutate(doc.id)}>
              <Undo2 aria-hidden />
              {t("documents.restore")}
            </Button>}
          </Bar>
        ) : (
          from &&
          at >= 0 && (
            <Bar text={t("documents.toSortAt", { n: at + 1, count: from.ids.length })}>
              {!doc.sorted && (!doc.date || doc.tags.length === 0) && (
                <Button variant="outline" size="sm" loading={leave.isPending} onClick={() => leave.mutate()}>
                  {t("documents.asItIs")}
                </Button>
              )}
              <Button size="sm" onClick={() => void goOn()}>
                {t(next ? "documents.next" : "documents.done")}
              </Button>
            </Bar>
          )
        )}
        <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,3fr)_minmax(18rem,2fr)]">
          {doc.type !== "application/pdf" ? (
            <a href={file} target="_blank" rel="noreferrer" className="overflow-hidden rounded-xl border bg-muted">
              <img src={file} alt={t("documents.preview", { title: doc.title })} className="mx-auto max-h-[80svh] max-lg:max-h-[45svh] w-auto max-w-full" />
            </a>
          ) : (
            // Phones show a PDF's first page in a frame, or nothing: there, Open is the way.
            !phone && <Frame src={file} title={t("documents.preview", { title: doc.title })} className="h-[80svh] w-full rounded-xl border bg-muted" />
          )}
          <div className="space-y-4">
            {!doc.deletedAt && (role === "viewer" ? <Seen doc={doc} /> : <Details doc={doc} />)}
            {friendsOn && !doc.shared && !doc.space && !doc.deletedAt && <Sharing doc={doc} />}
            {!doc.shared && role === "owner" && !doc.deletedAt && <MoveTo key={doc.space?.id} doc={doc} />}
            <Section
              title={t("documents.text")}
              actions={<StatusBadge doc={doc} />}
            >
              {doc.status === "read" && doc.text ? (
                <pre className="max-h-96 overflow-auto font-sans text-sm whitespace-pre-wrap" tabIndex={0}>
                  {doc.text}
                </pre>
              ) : (
                <p className="text-sm text-muted-foreground">
                  {t(doc.status === "read" ? "documents.noText" : doc.status === "failed" ? "documents.failedHint" : "documents.waitingHint")}
                </p>
              )}
            </Section>
            <div className="flex flex-wrap items-center gap-2">
              <span className="mr-auto text-sm text-muted-foreground">
                {[doc.pages > 0 && t("documents.pageCount", { count: doc.pages }), formatBytes(doc.size, i18n.language)].filter(Boolean).join("\u2003")}
              </span>
              {doc.status !== "waiting" && !doc.deletedAt && deletes && (
                <Button variant="outline" size="sm" loading={readAgain.isPending} onClick={() => readAgain.mutate()}>
                  {t("documents.readAgain")}
                </Button>
              )}
              {!deletes ? null : doc.deletedAt ? role === "owner" && (
                <ConfirmDialog
                  trigger={
                    <Button variant="destructive" size="sm" loading={remove.isPending}>
                      <Trash2 aria-hidden />
                      {t("documents.deleteForGood")}
                    </Button>
                  }
                  title={t("documents.deleteTitle", { title: doc.title })}
                  description={t("documents.deleteHint")}
                  confirmLabel={t("documents.deleteForGood")}
                  cancelLabel={t("documents.cancel")}
                  destructive
                  onConfirm={() => remove.mutate()}
                />
              ) : (
                <Button variant="destructive" size="sm" loading={trash.isPending} onClick={() => trash.mutate()}>
                  <Trash2 aria-hidden />
                  {t("documents.delete")}
                </Button>
              )}
            </div>
          </div>
        </div>
      </PageBody>
    </>
  );
}

/** Where the document is, and what to do about it. */
function Bar({ text, children }: { text: string; children: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center gap-2 rounded-xl border bg-card px-4 py-2">
      <p className="mr-auto text-sm">{text}</p>
      {children}
    </div>
  );
}

/** Whose a friend's document is, or who added one to a shared space. */
const whose = (doc: Doc, t: TFunction) =>
  doc.shared ? t("shares.by", { name: doc.shared.by.name }) : doc.space && doc.addedBy && t("spaces.addedBy", { name: doc.addedBy.name });

/** What a viewer sees of a document: its date, whose it is or its tags. */
function Seen({ doc }: { doc: Doc }) {
  const { t, i18n } = useTranslation();
  return (
    <Section title={t("documents.details")} description={whose(doc, t)}>
      <div className="space-y-2">
        {doc.date && <p className="text-sm">{t("shares.dated", { date: formatDate(doc.date, i18n.language) })}</p>}
        <TagChips tags={doc.tags} colorOf={colorOf} />
      </div>
    </Section>
  );
}

/** What can be changed about a document, each change saved as it is made; the tags of a friend's are theirs. */
function Details({ doc }: { doc: Doc }) {
  const { t, i18n } = useTranslation();
  const client = useQueryClient();
  const space = doc.space?.id ?? "";
  const tags = useQuery({ queryKey: ["documents", "tags", space], queryFn: () => api.tags(space) }).data ?? [];
  // The title being typed.
  const [title, setTitle] = useState<string>();
  const key = ["documents", "one", doc.id];
  const save = useMutation({
    scope: { id: doc.id }, // one after the other, so the last one made wins
    mutationKey: key,
    mutationFn: (edit: DocEdit) => api.editDocument(doc.id, edit),
    onMutate: async (edit) => {
      await client.cancelQueries({ queryKey: key });
      client.setQueryData<Doc>(key, (d) => d && { ...d, ...edit });
    },
    onSettled: () => {
      if (client.isMutating({ mutationKey: key }) === 1) void client.invalidateQueries({ queryKey: ["documents"] });
    },
  });
  const changeTags = (change: (tags: string[]) => string[]) => {
    // The cache has the last change before the page shows it.
    const now = client.getQueryData<Doc>(key)?.tags ?? doc.tags;
    const next = change(now);
    if (next !== now) save.mutate({ tags: next });
  };
  const saveTitle = () => {
    const typed = title?.trim();
    if (typed && typed !== doc.title) save.mutate({ title: typed });
    setTitle(undefined);
  };
  return (
    <Section
      title={t("documents.details")}
      description={whose(doc, t)}
      actions={
        <span role="status" className="text-sm text-muted-foreground">
          {save.isSuccess && t("documents.saved")}
        </span>
      }
    >
      <div className="space-y-4">
        <FloatingInput
          label={t("documents.title")}
          maxLength={200}
          value={title ?? doc.title}
          onChange={(e) => setTitle(e.target.value)}
          onBlur={saveTitle}
          onKeyDown={(e) => e.key === "Enter" && saveTitle()}
        />
        <DateField
          label={t("documents.date")}
          value={doc.date}
          locale={i18n.language === "fr" ? fr : enGB}
          onChange={(date) => save.mutate({ date })}
        />
        {!doc.shared && <TagField tags={doc.tags} known={tags.map((o) => o.name)} onChange={changeTags} />}
      </div>
    </Section>
  );
}
