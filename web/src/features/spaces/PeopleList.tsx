import { X } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingSelect } from "@kipit-labs/kipitidy/floating-select";
import { PersonRow } from "@kipit-labs/kipitidy/person-row";
import { useConnections } from "@kipit-labs/social";

import { pictureOf, type Share, type SpaceRole } from "@/lib/api";

type Props<R extends SpaceRole> = {
  label: string;
  people: Share<R>[];
  roles: readonly R[];
  busy: boolean;
  /** The person's own id, in a list they are in: they leave it another way. */
  me?: string;
  /** Without it, the list only shows who is there. */
  onPut?: (user: string, role: R) => void;
  onRemove: (user: string) => void;
  removeLabel: (name: string) => string;
};

/** People something is shared with, each with their role, to change or take away. */
export function PeopleList<R extends SpaceRole>({ label, people, roles, busy, me, onPut, onRemove, removeLabel }: Props<R>) {
  const { t } = useTranslation();
  return (
    <ul aria-label={label} className="space-y-3">
      {people.map(({ user, role }) => (
        <li key={user.id}>
          <PersonRow
            person={user}
            src={pictureOf(user)}
            action={
              onPut ? (
                <span className="flex items-center gap-1">
                  <FloatingSelect
                    size="sm"
                    label={t("shares.roleOf", { name: user.name })}
                    value={role}
                    onValueChange={(v) => onPut(user.id, v as R)}
                    options={roles.map((r) => ({ value: r, label: t(`spaces.${r}`) }))}
                    disabled={busy}
                    className="w-36"
                  />
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    className={user.id === me ? "invisible" : undefined}
                    aria-label={removeLabel(user.name)}
                    disabled={busy}
                    onClick={() => onRemove(user.id)}
                  >
                    <X aria-hidden />
                  </Button>
                </span>
              ) : (
                <span className="text-sm text-muted-foreground">{t(`spaces.${role}`)}</span>
              )
            }
          />
        </li>
      ))}
    </ul>
  );
}

/** Picks one more friend; with none at all, leads to making some. */
export function AddFriend({ label, taken, busy, onAdd }: { label: string; taken: { user: { id: string } }[]; busy: boolean; onAdd: (user: string) => void }) {
  const { t } = useTranslation();
  const friends = useConnections().data?.friends;
  if (!friends) return null;
  const left = friends.filter((f) => !taken.some((s) => s.user.id === f.id));
  if (left.length > 0)
    return <FloatingSelect label={label} value="" onValueChange={onAdd} options={left.map((f) => ({ value: f.id, label: f.name }))} disabled={busy} />;
  if (friends.length > 0) return null;
  return (
    <p className="text-sm text-muted-foreground">
      {t("shares.noFriends")}{" "}
      <Link to="/friends" className="font-medium text-primary underline underline-offset-4">
        {t("shares.addFriends")}
      </Link>
    </p>
  );
}
