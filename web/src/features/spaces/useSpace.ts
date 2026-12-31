import { useQuery } from "@tanstack/react-query";
import { useLocation } from "react-router";

import { api } from "@/lib/api";

export const useSpaces = () => useQuery({ queryKey: ["spaces"], queryFn: api.spaces });

/** The space the app is in: a shared one's pages are under /spaces/:id, its base; every other is of the person's own, whose
 * id is "" here as in the API. */
export function useSpace() {
  const { data } = useSpaces();
  const id = useLocation().pathname.match(/^\/spaces\/(\w+)/)?.[1] ?? "";
  const space = data?.find((s) => (id ? s.id === id : s.personal));
  const role = id ? space?.role : "owner";
  return {
    id,
    base: id && `/spaces/${id}`,
    space,
    /** Known not to be one of the person's: deleted, or they were removed. */
    gone: !!data && !space,
    canEdit: role === "owner" || role === "editor",
    owns: role === "owner",
  };
}
