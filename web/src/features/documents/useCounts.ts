import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import { useSpace } from "@/features/spaces/useSpace";
import { api } from "@/lib/api";

const READING_MS = 2000;

/** How many documents of the space the app is in are to sort. While the server reads some, each one read brings its tags and title everywhere. */
export function useCounts() {
  const client = useQueryClient();
  const { id: space } = useSpace();
  const counts = useQuery({
    queryKey: ["documents", "counts", space],
    queryFn: () => api.counts(space),
    refetchInterval: (q) => !!q.state.data?.waiting && READING_MS,
  }).data;
  const waiting = counts?.waiting;
  useEffect(() => {
    if (waiting !== undefined) void client.invalidateQueries({ queryKey: ["documents"], predicate: (q) => q.queryKey[1] !== "counts" });
  }, [client, waiting]);
  return counts?.toSort ?? 0;
}
