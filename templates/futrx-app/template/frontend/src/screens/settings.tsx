import { useSetting } from "#core/hooks/use-setting.ts";
import { moment } from "#core/services/format.ts";
import type { Theme } from "#core/state/theme.ts";
import { appVersion } from "#core/state/updates.ts";
import { BackupCard } from "#core/ui/backup-card.tsx";
import { Card, List, Row } from "#core/ui/card.tsx";
import { Segmented } from "#core/ui/field.tsx";
import { icons } from "#core/ui/icons.ts";
import { InstallCard } from "#core/ui/install-card.tsx";
import { Screen } from "#core/ui/shell.tsx";
import { NotificationsCard } from "#modules/notifications/ui/notifications-card.tsx";
import { about } from "../about.ts";

const THEMES: { value: Theme; label: string }[] = [
  { value: "system", label: "Automatic" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" }
];

export default function Settings() {
  const [theme, setTheme] = useSetting<Theme>("theme", "system");
  const version = appVersion();
  return (
    <Screen title="Settings" width="text" backTo="/">
      <InstallCard name={about.name} logo={about.logo} />
      <NotificationsCard />
      <Card title="Appearance" icon={icons.Sun} tone="amber">
        <Segmented label="Appearance" options={THEMES} value={theme} onChange={setTheme} />
      </Card>
      <BackupCard name={about.name} />
      <Card title="About" icon={icons.Monitor} tone="violet">
        <List label="About">
          <Row title="This device" text="What it can do, and what is saved on it" icon={icons.Smartphone} tone="violet" to="/settings/device" />
          <Row title="Version" text={version ? `Made ${moment(version)}` : "Not built"} icon={icons.RefreshCw} tone="emerald" />
        </List>
      </Card>
    </Screen>
  );
}
