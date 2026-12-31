import { useMutation, useQueryClient } from "@tanstack/react-query";

import { api, type View } from "@/lib/api";

/** What each view is called. */
export const titles = { "": "nav.documents", "to-sort": "nav.toSort", trash: "nav.trash", shared: "nav.shared" };

/** The list a document was opened from, in the router's state: its view, and its documents in order. */
export type From = { view: View; ids: string[] };

/** Takes a document, by its id, out of the trash. */
export function useRestore() {
  const client = useQueryClient();
  return useMutation({ mutationFn: api.restoreDocument, onSuccess: () => client.invalidateQueries({ queryKey: ["documents"] }) });
}
