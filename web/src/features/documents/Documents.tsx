import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CircleCheck, Files, FolderSymlink, Plus, Search, Trash2, Undo2 } from "lucide-react";
import { useRef } from "react";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { FileDropOverlay, FilePicker } from "@kipit-labs/kipitidy/file-picker";
import { FileGrid, FileTile } from "@kipit-labs/kipitidy/file-grid";
import { FileViewSwitch, useFileView } from "@kipit-labs/kipitidy/file-view";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { InstallCard } from "@kipit-labs/kipitidy/install-card";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kipit-labs/kipitidy/table";
import { TagChips } from "@kipit-labs/kipitidy/tag-chips";
import { PageBody } from "@kipit-labs/kipitidy/top-bar";

import { TopBar } from "@/features/layout/TopBar";
import { useSpace } from "@/features/spaces/useSpace";
import { api, type Doc, type View } from "@/lib/api";
import { errorMessage } from "@/lib/errors";

import { colorOf, formatDate } from "./format";
import { Preview, Snippet, StatusBadge, Thumb } from "./parts";
import { type From, titles, useRestore } from "./trash";
import { useUpload } from "./useUpload";

/** How often the list is asked again while the server reads some of it. */
const READING_MS = 2000;
const ACCEPT = "application/pdf,image/jpeg,image/png";

const hints = { "to-sort": "documents.toSortHint", trash: "documents.trashHint", shared: "shares.withMeHint" };
const empty = {
  "to-sort": { icon: CircleCheck, title: "documents.toSortEmpty" },
  trash: { icon: Trash2, title: "documents.trashEmpty" },
  shared: { icon: FolderSymlink, title: "shares.withMeEmpty" },
};

/** The documents of a view, searchable by title and text and by tag; those kept have where to add some. */
export function Documents({ view }: { view: View }) {
  const { t } = useTranslation();
  const { id: space, canEdit, owns } = useSpace();
  // In the address, so coming back from a document finds the same list.
  const [params, setParams] = useSearchParams();
  const q = params.get("q") ?? "";
  const tag = params.get("tag") ?? "";
  const pick = (name: string, value: string) =>
    setParams(
      (p) => {
        if (value) p.set(name, value);
        else p.delete(name);
        return p;
      },
      { replace: true, preventScrollReset: true },
    );
  const [shown, setShown] = useFileView("kipitdocs.view", "grid");
  const upload = useUpload();
  const onFiles = (files: File[]) => void upload.add(files);
  const tags = useQuery({ queryKey: ["documents", "tags", space], queryFn: () => api.tags(space) }).data ?? [];
  const pages = useInfiniteQuery({
    queryKey: ["documents", "list", space, view, q, tag],
    queryFn: ({ pageParam }) => api.documents(space, view, q, tag, pageParam),
    initialPageParam: 0,
    getNextPageParam: (p) => p.next,
    placeholderData: keepPreviousData,
    refetchInterval: (query) => query.state.data?.pages.some((p) => p.documents.some((d) => d.status === "waiting")) && READING_MS,
  });
  const docs = pages.data?.pages.flatMap((p) => p.documents) ?? [];
  const filtered = !!(q || tag);

  return (
    <>
      <TopBar
        crumbs={[{ label: t(titles[view]) }]}
        actions={
          view === "trash"
            ? owns && docs.length > 0 && !filtered && <EmptyTrash />
            : view === "" && canEdit && <AddButton disabled={!!upload.status} onFiles={onFiles} />
        }
      />
      <FileDropOverlay
        page
        title={t("documents.overTitle")}
        disabled={view !== "" || !canEdit || !!upload.status || (docs.length === 0 && !filtered)}
        onFiles={onFiles}
      />
      <PageBody>
        {view !== "" && <p className="text-sm text-muted-foreground">{t(hints[view])}</p>}
        <InstallCard
          title={t("install.title")}
          description={t("install.description")}
          iosDescription={t("install.ios")}
          installLabel={t("install.install")}
          failedLabel={t("errors.generic")}
          dismissLabel={t("install.dismiss")}
        />
        <p role="status" className="text-sm text-muted-foreground empty:hidden">
          {upload.status}
        </p>
        <div className="flex flex-wrap items-center gap-3">
          <FloatingInput
            type="search"
            size="sm"
            label={t("documents.search")}
            icon={<Search className="size-4" />}
            value={q}
            onChange={(e) => pick("q", e.target.value)}
            className="min-w-64 flex-1"
          />
          {view === "" && (tags.length > 0 || tag) && (
            <FloatingSelect
              size="sm"
              label={t("documents.tag")}
              // No tag can be this one: they are trimmed.
              value={tag || " "}
              onValueChange={(v) => pick("tag", v.trim())}
              options={[
                { value: " ", label: t("documents.allTags") },
                ...(tag && !tags.some((o) => o.name === tag) ? [{ value: tag, label: tag }] : []),
                ...tags.map((o) => ({ value: o.name, label: `${o.name} (${o.count})` })),
              ]}
              className="w-48 max-md:flex-1 max-md:basis-40"
            />
          )}
          <FileViewSwitch
            size="lg"
            view={shown}
            onViewChange={setShown}
            labels={{ view: t("documents.view"), grid: t("documents.viewGrid"), list: t("documents.viewList") }}
          />
        </div>
        {pages.isPending ? (
          <Loading />
        ) : pages.isError ? (
          <div role="alert" className="flex flex-col items-center gap-4 py-8 text-center">
            <p>{errorMessage(pages.error)}</p>
            <Button variant="outline" onClick={() => void pages.refetch()}>
              {t("common.retry")}
            </Button>
          </div>
        ) : docs.length === 0 ? (
          filtered ? (
            <EmptyState icon={Search} title={t("documents.noMatch")} description={t("documents.noMatchHint")} />
          ) : view !== "" ? (
            <EmptyState icon={empty[view].icon} title={t(empty[view].title)} />
          ) : !canEdit ? (
            <EmptyState icon={Files} title={t("spaces.empty")} />
          ) : (
            <FilePicker
              title={t("documents.dropTitle")}
              hint={t("documents.hint")}
              buttonLabel={t("documents.choose")}
              accept={ACCEPT}
              multiple
              disabled={!!upload.status}
              onFiles={onFiles}
            />
          )
        ) : (
          <>
            {shown === "grid" ? (
              <DocGrid docs={docs} view={view} />
            ) : (
              <>
                <div className="max-md:hidden">
                  <DocTable docs={docs} view={view} />
                </div>
                <DocList docs={docs} view={view} />
              </>
            )}
            {pages.hasNextPage && (
              <Button variant="outline" className="w-full" loading={pages.isFetchingNextPage} onClick={() => void pages.fetchNextPage()}>
                {t("documents.more")}
              </Button>
            )}
          </>
        )}
      </PageBody>
    </>
  );
}

/** Picks files to add; files dropped anywhere on the page are added too. */
function AddButton({ disabled, onFiles }: { disabled: boolean; onFiles: (files: File[]) => void }) {
  const { t } = useTranslation();
  const input = useRef<HTMLInputElement>(null);
  return (
    <>
      <input
        ref={input}
        type="file"
        multiple
        hidden
        accept={ACCEPT}
        onChange={(e) => {
          onFiles([...(e.target.files ?? [])]);
          e.target.value = ""; // the same file can be picked again
        }}
      />
      <Button size="sm" disabled={disabled} onClick={() => input.current?.click()}>
        <Plus aria-hidden />
        {t("documents.add")}
      </Button>
    </>
  );
}

/** Deletes all of the trash for good, once asked. */
function EmptyTrash() {
  const { t } = useTranslation();
  const client = useQueryClient();
  const { id: space } = useSpace();
  const empty = useMutation({ mutationFn: () => api.emptyTrash(space), onSuccess: () => client.invalidateQueries({ queryKey: ["documents"] }) });
  return (
    <ConfirmDialog
      trigger={
        <Button variant="destructive" size="sm" loading={empty.isPending}>
          <Trash2 aria-hidden />
          {t("documents.emptyTrash")}
        </Button>
      }
      title={t("documents.emptyTrashTitle")}
      description={t("documents.emptyTrashHint")}
      confirmLabel={t("documents.emptyTrash")}
      cancelLabel={t("documents.cancel")}
      destructive
      onConfirm={() => empty.mutate()}
    />
  );
}

function RestoreButton({ doc, icon, className }: { doc: Doc; icon?: boolean; className?: string }) {
  const { t } = useTranslation();
  const restore = useRestore();
  return (
    <Button
      variant={icon ? "ghost" : "outline"}
      size={icon ? "icon-sm" : "sm"}
      className={className}
      aria-label={t("documents.restoreOne", { title: doc.title })}
      loading={restore.isPending}
      onClick={() => restore.mutate(doc.id)}
    >
      <Undo2 aria-hidden />
      {!icon && t("documents.restore")}
    </Button>
  );
}

/** What a document's page is told of the list that opened it. */
const from = (docs: Doc[], view: View): From => ({ view, ids: docs.map((d) => d.id) });

type ListProps = { docs: Doc[]; view: View };

/** Each document's first page, to know it by sight; its tags and pages are the list's to show. */
function DocGrid({ docs, view }: ListProps) {
  const { t, i18n } = useTranslation();
  const { base } = useSpace();
  return (
    <FileGrid aria-label={t(titles[view])}>
      {docs.map((d) => (
        <FileTile
          key={d.id}
          name={d.title}
          link={<Link to={`${base}/documents/${d.id}`} state={from(docs, view)} title={d.title} />}
          preview={<Preview doc={d} />}
          meta={
            <>
              {d.shared && <span className="block truncate">{t("shares.by", { name: d.shared.by.name })}</span>}
              {d.date && formatDate(d.date, i18n.language)}
              {d.status !== "read" && (
                <span className="mt-1 block">
                  <StatusBadge doc={d} />
                </span>
              )}
              <Snippet text={d.snippet} className="mt-1 line-clamp-3 whitespace-normal wrap-anywhere" />
            </>
          }
          actions={view === "trash" && <RestoreButton doc={d} icon />}
        />
      ))}
    </FileGrid>
  );
}

function DocTable({ docs, view }: ListProps) {
  const { t, i18n } = useTranslation();
  const { base } = useSpace();
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead className="w-full">{t("documents.title")}</TableHead>
          <TableHead>{t(view === "shared" ? "shares.owner" : "documents.tags")}</TableHead>
          <TableHead className="text-right">{t("documents.pages")}</TableHead>
          <TableHead>{t("documents.date")}</TableHead>
          {view === "trash" && <TableHead />}
        </TableRow>
      </TableHeader>
      <TableBody>
        {docs.map((d) => (
          <TableRow key={d.id} className="relative">
            <TableCell className="max-w-0 whitespace-normal">
              <span className="flex items-center gap-4">
                <Thumb doc={d} className="h-20 w-15" />
                <span className="min-w-0">
                  <span className="flex items-center gap-2">
                    <Link to={`${base}/documents/${d.id}`} state={from(docs, view)} className="truncate font-medium after:absolute after:inset-0 hover:underline">
                      {d.title}
                    </Link>
                    <StatusBadge doc={d} />
                  </span>
                  <Snippet text={d.snippet} className="mt-1 line-clamp-2 text-sm text-muted-foreground" />
                </span>
              </span>
            </TableCell>
            <TableCell>
              {d.shared ? d.shared.by.name : <TagChips tags={d.tags} colorOf={colorOf} max={3} />}
            </TableCell>
            <TableCell className="text-right text-muted-foreground tabular-nums">{d.pages || ""}</TableCell>
            <TableCell className="text-muted-foreground">{d.date && formatDate(d.date, i18n.language)}</TableCell>
            {view === "trash" && (
              <TableCell>
                {/* Over the row's link. */}
                <RestoreButton doc={d} className="relative z-10" />
              </TableCell>
            )}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function DocList({ docs, view }: ListProps) {
  const { t, i18n } = useTranslation();
  const { base } = useSpace();
  return (
    <ul className="divide-y rounded-xl border bg-card md:hidden">
      {docs.map((d) => (
        <li key={d.id}>
          <Link to={`${base}/documents/${d.id}`} state={from(docs, view)} className="flex items-start gap-3 p-3">
            <Thumb doc={d} className="h-20 w-15" />
            <span className="min-w-0 flex-1 space-y-1">
              <span className="flex items-start gap-2">
                <span className="line-clamp-2 min-w-0 font-medium wrap-anywhere">{d.title}</span>
                <StatusBadge doc={d} />
              </span>
              <span className="block text-xs text-muted-foreground">
                {[d.date && formatDate(d.date, i18n.language), d.pages > 0 && t("documents.pageCount", { count: d.pages })].filter(Boolean).join("\u2003")}
              </span>
              <Snippet text={d.snippet} className="line-clamp-2 text-sm text-muted-foreground" />
              {d.shared && <span className="block text-xs text-muted-foreground">{t("shares.by", { name: d.shared.by.name })}</span>}
              <TagChips tags={d.tags} colorOf={colorOf} />
            </span>
          </Link>
          {view === "trash" && (
            <div className="px-3 pb-3">
              <RestoreButton doc={d} />
            </div>
          )}
        </li>
      ))}
    </ul>
  );
}
