import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { X } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { PersonRow } from "@kipit-labs/kipitidy/person-row";
import { Section } from "@kipit-labs/kipitidy/section";
import { useConnections } from "@kipit-labs/social";

import { api, type Doc, pictureOf, type Role } from "@/lib/api";

/** Who a document is shared with, and sharing it with one more friend, who can view it until said otherwise. */
export function Sharing({ doc }: { doc: Doc }) {
  const { t } = useTranslation();
  const client = useQueryClient();
  const key = ["documents", "shares", doc.id];
  const shares = useQuery({ queryKey: key, queryFn: () => api.shares(doc.id) }).data;
  const friends = useConnections().data?.friends;
  const onSettled = () => client.invalidateQueries({ queryKey: key });
  const put = useMutation({ mutationFn: ({ user, role }: { user: string; role: Role }) => api.share(doc.id, user, role), onSettled });
  const remove = useMutation({ mutationFn: (user: string) => api.unshare(doc.id, user), onSettled });
  if (!shares || !friends) return null;
  const left = friends.filter((f) => !shares.some((s) => s.user.id === f.id));
  const busy = put.isPending || remove.isPending;
  return (
    <Section title={t("shares.title")} description={t("shares.hint")}>
      <div className="space-y-4">
        {shares.length > 0 && (
          <ul aria-label={t("shares.title")} className="space-y-3">
            {shares.map(({ user, role }) => (
              <li key={user.id}>
                <PersonRow
                  person={user}
                  src={pictureOf(user)}
                  action={
                    <span className="flex items-center gap-1">
                      <FloatingSelect
                        size="sm"
                        label={t("shares.roleOf", { name: user.name })}
                        value={role}
                        onValueChange={(v) => put.mutate({ user: user.id, role: v as Role })}
                        options={(["viewer", "editor"] as const).map((r) => ({ value: r, label: t(`shares.${r}`) }))}
                        disabled={busy}
                        className="w-36"
                      />
                      <Button variant="ghost" size="icon-sm" aria-label={t("shares.stop", { name: user.name })} disabled={busy} onClick={() => remove.mutate(user.id)}>
                        <X aria-hidden />
                      </Button>
                    </span>
                  }
                />
              </li>
            ))}
          </ul>
        )}
        {left.length > 0 ? (
          <FloatingSelect
            label={t("shares.add")}
            value=""
            onValueChange={(user) => put.mutate({ user, role: "viewer" })}
            options={left.map((f) => ({ value: f.id, label: f.name }))}
            disabled={busy}
          />
        ) : (
          friends.length === 0 && (
            <p className="text-sm text-muted-foreground">
              {t("shares.noFriends")}{" "}
              <Link to="/friends" className="font-medium text-primary underline underline-offset-4">
                {t("shares.addFriends")}
              </Link>
            </p>
          )
        )}
      </div>
    </Section>
  );
}
