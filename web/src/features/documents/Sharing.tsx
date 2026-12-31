import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Section } from "@kipit-labs/kipitidy/section";

import { AddFriend, PeopleList } from "@/features/spaces/PeopleList";
import { api, type Doc, type Role } from "@/lib/api";

const roles = ["viewer", "editor"] as const;

/** Who a document is shared with, and sharing it with one more friend, who can view it until said otherwise. */
export function Sharing({ doc }: { doc: Doc }) {
  const { t } = useTranslation();
  const client = useQueryClient();
  const key = ["documents", "shares", doc.id];
  const shares = useQuery({ queryKey: key, queryFn: () => api.shares(doc.id) }).data;
  const onSettled = () => client.invalidateQueries({ queryKey: key });
  const put = useMutation({ mutationFn: ({ user, role }: { user: string; role: Role }) => api.share(doc.id, user, role), onSettled });
  const remove = useMutation({ mutationFn: (user: string) => api.unshare(doc.id, user), onSettled });
  if (!shares) return null;
  const busy = put.isPending || remove.isPending;
  return (
    <Section title={t("shares.title")} description={t("shares.hint")}>
      <div className="space-y-4">
        {shares.length > 0 && (
          <PeopleList
            label={t("shares.title")}
            people={shares}
            roles={roles}
            busy={busy}
            onPut={(user, role) => put.mutate({ user, role })}
            onRemove={remove.mutate}
            removeLabel={(name) => t("shares.stop", { name })}
          />
        )}
        <AddFriend label={t("shares.add")} taken={shares} busy={busy} onAdd={(user) => put.mutate({ user, role: "viewer" })} />
      </div>
    </Section>
  );
}
