import { AccountPage, Setting } from "@kipit-labs/accounts";
import { useTranslation } from "react-i18next";
import { ThemeSelect } from "@kipit-labs/kipitidy/theme-select";

/** Settings: the account (profile, language, password, passkeys, second factors, sessions, deletion), with the theme in
 * its profile. */
export function Me() {
  const { t } = useTranslation();
  return (
    <AccountPage
      profile={
        <Setting label={t("settings.theme")}>
          <ThemeSelect size="sm" />
        </Setting>
      }
    >
      <p className="text-sm text-muted-foreground">{t("settings.private")}</p>
    </AccountPage>
  );
}
