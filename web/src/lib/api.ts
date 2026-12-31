import type { Account, AuthState as AccountsState } from "@kipit-labs/accounts";
import type { AppTheme } from "@kipit-labs/kipitidy/app-theme";

export { isAdmin } from "@kipit-labs/accounts";

export class ApiError extends Error {
  readonly status: number;
  /** Names the error for the UI, which shows errors.<code> in its language. */
  readonly code?: string;
  /** Values the message for code is built from, e.g. a length limit. */
  readonly params?: Record<string, string | number>;

  constructor(status: number, message: string, code?: string, params?: Record<string, string | number>) {
    super(message);
    this.status = status;
    this.code = code;
    this.params = params;
  }
}

/** A request to the API, path under /api; a failure throws ApiError. */
export async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (typeof init.body === "string") headers.set("Content-Type", "application/json"); // a file has its own
  const res = await fetch(`/api${path}`, { ...init, headers, credentials: "same-origin" });
  if (!res.ok) {
    let body: { error?: string; code?: string; params?: Record<string, string | number> } = {};
    try {
      body = await res.json();
    } catch {
      // Non-JSON error body.
    }
    throw new ApiError(res.status, body.error ?? res.statusText, body.code, body.params);
  }
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
}

/** The accounts package's requests, made by request so they throw ApiError: url is the full path, /api included. */
export const fetcher = <T>(url: string, init: RequestInit) => request<T>(url.replace(/^\/api/, ""), init);

/** The account of the accounts module, with the version of their picture at kipitid and their id there, for the
 * generated avatar. */
export type User = Account & { picture?: string; avatarId?: string };

/** The accounts module's state; oidc is the provider's issuer, when there is one, account its account page when it is
 * kipitid. */
export type AuthState = AccountsState<User> & { oidc?: string; account?: string; /** The look kipitid's admin has the app take, unset for its own. */ theme?: AppTheme };

/** Where a person's picture is, kipitid's served by the API; undefined without one, for the generated avatar. */
export const pictureOf = (p: { id: string; picture?: string }) =>
  p.picture ? `/api/social/people/${encodeURIComponent(p.id)}/picture?v=${encodeURIComponent(p.picture)}` : undefined;

/** waiting: the server is still to read it. */
export type Status = "waiting" | "read" | "failed";

export type Doc = {
  id: string;
  title: string;
  /** Its file's media type: application/pdf, image/jpeg or image/png. */
  type: string;
  size: number;
  /** 0 until it is read. */
  pages: number;
  /** YYYY-MM-DD, "" for none. */
  date: string;
  tags: string[];
  status: Status;
  /** Whether it has a thumbnail, at thumbURL. */
  thumb: boolean;
  createdAt: string;
  /** Wanted as it is: not to sort, even without a tag or a date. */
  sorted: boolean;
  /** When it went to the trash; absent when it isn't there. */
  deletedAt?: string;
  /** Where a search matched, each match between \x02 and \x03. */
  snippet?: string;
  /** What was read in it, only when asked for by its id. */
  text?: string;
  /** On a friend's document, whose it is and what one may do; its tags are then left out. */
  shared?: { by: Person; role: Role };
};

/** What a friend may do with a document shared with them: see it, or change its title and date too. */
export type Role = "viewer" | "editor";

export type Person = { id: string; name: string; picture?: string; avatarId?: string };

export type Share = { user: Person; role: Role };

export type DocEdit = Partial<Pick<Doc, "title" | "date" | "tags" | "sorted">>;

/** The most relevant to a search first, else the latest; next is the offset of the page after. */
export type DocPage = { documents: Doc[]; next?: number };

/** A part of the documents: those kept, those of them without a tag or a date, those in the trash; or those friends share. */
export type View = "" | "to-sort" | "trash" | "shared";

/** Tags the documents with the words of text, one after the other; missing is how many of them lack the tag. */
export type TagRule = { id: string; text: string; tag: string; missing: number };

export type Tag = { name: string; count: number };

/** Where a document's file is. */
export const fileURL = (id: string) => `/api/documents/${id}/file`;

export const thumbURL = (id: string) => `/api/documents/${id}/thumb`;

export const api = {
  authState: () => request<AuthState>("/auth/state", { signal: AbortSignal.timeout(10_000) }),
  documents: (view: View, q: string, tag: string, offset: number) =>
    request<DocPage>(`/documents?${new URLSearchParams({ view, q, tag, offset: String(offset) })}`),
  document: (id: string) => request<Doc>(`/documents/${id}`),
  addDocument: (file: File) => request<Doc>(`/documents?${new URLSearchParams({ name: file.name })}`, { method: "POST", body: file }),
  editDocument: (id: string, edit: DocEdit) => request<Doc>(`/documents/${id}`, { method: "PATCH", body: JSON.stringify(edit) }),
  counts: () => request<{ toSort: number; waiting: number }>("/documents/counts"),
  /** Moves it to the trash. */
  trashDocument: (id: string) => request<void>(`/documents/${id}`, { method: "DELETE" }),
  restoreDocument: (id: string) => request<void>(`/documents/${id}/restore`, { method: "POST" }),
  /** Deletes it, already in the trash, for good. */
  deleteTrashed: (id: string) => request<void>(`/trash/${id}`, { method: "DELETE" }),
  emptyTrash: () => request<void>("/trash", { method: "DELETE" }),
  tagRules: () => request<TagRule[]>("/tag-rules"),
  addTagRule: (text: string, tag: string) => request<void>("/tag-rules", { method: "POST", body: JSON.stringify({ text, tag }) }),
  deleteTagRule: (id: string) => request<void>(`/tag-rules/${id}`, { method: "DELETE" }),
  applyTagRule: (id: string) => request<void>(`/tag-rules/${id}/apply`, { method: "POST" }),
  readAgain: (id: string) => request<void>(`/documents/${id}/read`, { method: "POST" }),
  shares: (id: string) => request<Share[]>(`/documents/${id}/shares`),
  /** Shares it with a friend, or changes their role. */
  share: (id: string, user: string, role: Role) => request<void>(`/documents/${id}/shares/${user}`, { method: "PUT", body: JSON.stringify({ role }) }),
  unshare: (id: string, user: string) => request<void>(`/documents/${id}/shares/${user}`, { method: "DELETE" }),
  tags: () => request<Tag[]>("/tags"),
};
