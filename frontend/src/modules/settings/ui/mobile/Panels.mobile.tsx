import { useEffect, useState } from "react";
import { Pressable, ScrollView, Text, View } from "react-native";
import { Heading, Row, Action, useTheme } from "@/core/ui/mobile/Controls";
import { useMobileRemote } from "@/core/hooks/mobile/useMobileRemote";
import type { WorkspaceState } from "@/modules/workspace/hooks/mobile/useMobileWorkspace";
import type {
  AppInstance,
  MarketplaceListing,
  AppUIExtension,
} from "@/modules/applications/models/application";
import type { ServerInfo } from "@/modules/server/models/serverInfo";
import type { SelfUpdateStatus } from "@/modules/server/models/selfUpdate";

const labels: Record<string, string> = {
  appearance: "Appearance",
  notifications: "Notifications",
  harnesses: "Harnesses",
  applications: "Applications",
  usage: "Usage",
  audit: "Audit log",
  email: "Email",
  info: "Info",
  updates: "Updates",
  users: "Users",
  permissions: "Permissions",
  settings: "Settings",
};
function Card({ title, body }: { title: string; body?: string }) {
  const t = useTheme();
  return (
    <View
      className="rounded-[14px] p-4 gap-1 border"
      style={{ backgroundColor: t.surface, borderColor: t.composerEdge }}
    >
      <Text
        selectable
        className="font-semibold text-sm"
        style={{ color: t.bright }}
      >
        {title}
      </Text>
      {!!body && (
        <Text
          selectable
          className="font-sans text-[13px] leading-5"
          style={{ color: t.muted }}
        >
          {body}
        </Text>
      )}
    </View>
  );
}
function Apps({
  state: s,
  initial,
}: {
  state: WorkspaceState;
  initial: string;
}) {
  const { request } = useMobileRemote();
  const t = useTheme();
  const [tab, select] = useState(
    initial === "applications" ? "Installed" : initial,
  );
  const [instances, setInstances] = useState<AppInstance[]>([]);
  const [market, setMarket] = useState<MarketplaceListing[]>([]);
  const [pending, setPending] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const base =
    tab === "Project"
      ? "/api/projects/" + s.projectId + "/applications"
      : "/api/applications";
  useEffect(() => {
    let live = true;
    setError("");
    setLoading(true);
    const result =
      tab === "Marketplace"
        ? request<MarketplaceListing[]>(
            s.origin,
            "/api/applications/marketplace",
          ).then((rows) => {
            if (live) setMarket(rows);
          })
        : request<AppInstance[]>(s.origin, base).then((rows) => {
            if (live) setInstances(rows);
          });
    result
      .catch((e) => {
        if (live) setError(e.message);
      })
      .finally(() => {
        if (live) setLoading(false);
      });
    return () => {
      live = false;
    };
  }, [tab, base, s.origin]);
  return (
    <View className="gap-3">
      <View
        className="flex-row gap-1 p-1 rounded-lg self-start"
        style={{ backgroundColor: t.surface }}
      >
        {[
          "Installed",
          ...(s.projectId ? ["Project"] : []),
          ...(s.session?.isAdmin ? ["Marketplace"] : []),
        ].map((item) => (
          <Pressable
            key={item}
            onPress={() => select(item)}
            className="rounded-md px-3 py-2"
            style={{ backgroundColor: item === tab ? t.tint : undefined }}
          >
            <Text className="font-medium text-[13px]" style={{ color: t.text }}>
              {item}
            </Text>
          </Pressable>
        ))}
      </View>
      {loading ? (
        <Card title="Loading applications…" />
      ) : error ? (
        <Card title={error} />
      ) : tab === "Marketplace" ? (
        market.map((app) => (
          <Card
            key={app.id}
            title={app.name}
            body={[
              app.version,
              app.installed ? "Installed" : "Available",
              app.description,
            ]
              .filter(Boolean)
              .join(" · ")}
          />
        ))
      ) : (
        <>
          {!instances.length && <Card title="No apps installed." />}
          {instances.map((app) => {
            const action = app.status === "running" ? "stop" : "start";
            return (
              <View key={app.id} className="gap-1">
                <Card
                  title={app.name}
                  body={[
                    app.status,
                    app.applicationVersion,
                    app.externalPort ? "Port " + app.externalPort : "",
                    app.error,
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                />
                <Row
                  name="Settings"
                  label={
                    pending === app.id
                      ? "Confirm " + action
                      : action === "stop"
                        ? "Stop"
                        : "Start"
                  }
                  onPress={() => {
                    if (pending !== app.id) {
                      setPending(app.id);
                      return;
                    }
                    s.run(async () => {
                      const result = await request<AppInstance>(
                        s.origin,
                        base + "/" + encodeURIComponent(app.id) + "/" + action,
                        "POST",
                      );
                      setInstances((rows) =>
                        rows.map((r) => (r.id === result.id ? result : r)),
                      );
                      setPending("");
                    });
                  }}
                />
              </View>
            );
          })}
        </>
      )}
    </View>
  );
}
type Item = { title: string; body?: string };
async function readPanel(
  request: ReturnType<typeof useMobileRemote>["request"],
  origin: string,
  id: string,
): Promise<Item[]> {
  const get = <T,>(path: string) => request<T>(origin, path);
  switch (id) {
    case "info": {
      const { host } = await get<ServerInfo>("/api/server/info");
      return [
        {
          title: host.hostname,
          body: [host.os, host.architecture, host.appVersion].join(" · "),
        },
      ];
    }
    case "updates": {
      const status = await get<SelfUpdateStatus>("/api/admin/update/status");
      return [
        { title: "Application version", body: status.currentVersion },
        {
          title: "Latest release",
          body: status.lastCheck?.latestTag || "No release check yet",
        },
      ];
    }
    case "users":
      return (
        await get<{ email: string; role: string }[]>("/api/admin/users")
      ).map((user) => ({ title: user.email, body: user.role }));
    case "permissions":
      return (
        await get<{ name: string; description: string }[]>(
          "/api/admin/permissions/roles",
        )
      ).map((role) => ({ title: role.name, body: role.description }));
    case "audit":
      return (
        await get<{ entries: { action: string; at: string }[] }>(
          "/api/admin/audit",
        )
      ).entries.map((row) => ({ title: row.action, body: row.at }));
    case "notifications":
      return [
        {
          title: "Push notifications",
          body: (await get<{ enabled: boolean }>("/api/push/config")).enabled
            ? "Enabled on this server"
            : "Disabled on this server",
        },
      ];
    case "email":
      return [
        {
          title: "Email delivery",
          body: (await get<{ configured: boolean }>("/api/admin/email"))
            .configured
            ? "Configured"
            : "Not configured",
        },
      ];
    case "usage": {
      const data = await get<{ totals?: Record<string, number> }>(
        "/api/usage/summary",
      );
      return Object.entries(data.totals || {}).map(([title, value]) => ({
        title,
        body: String(value),
      }));
    }
    default:
      return [];
  }
}
export function Panel({
  state: s,
  id,
  change,
}: {
  state: WorkspaceState;
  id: string;
  change: (name: string) => void;
}) {
  const { request } = useMobileRemote();
  const t = useTheme();
  const [confirm, setConfirm] = useState(false);
  const [items, setItems] = useState<Item[]>([]);
  const [error, setError] = useState("");
  useEffect(() => {
    let live = true;
    readPanel(request, s.origin, id)
      .then((rows) => {
        if (live) setItems(rows);
      })
      .catch((e) => {
        if (live) setError(e.message);
      });
    return () => {
      live = false;
    };
  }, [id, s.origin]);

  return (
    <View className="flex-1">
      <Heading title={labels[id] || "Remote"} back={() => change("")} />
      <ScrollView>
        <View className="p-6 gap-4">
          <Text
            className="font-semibold text-[28px] tracking-[-0.98px]"
            style={{ color: t.bright }}
          >
            {labels[id] || "Remote"}
          </Text>
          {id === "settings" ? (
            <>
              <Card title={s.session?.email || "Account"} />
              {Object.entries(labels)
                .filter(
                  ([key]) =>
                    key !== "settings" &&
                    (s.session?.isAdmin ||
                      ["appearance", "notifications", "harnesses"].includes(
                        key,
                      )),
                )
                .map(([key, label]) => (
                  <Row
                    key={key}
                    name="ChevronRight"
                    label={label}
                    onPress={() => change(key)}
                  />
                ))}
              <Row
                name="LogOut"
                label="Log out"
                onPress={() => s.run(s.logout)}
              />
            </>
          ) : id === "applications" ? (
            <Apps state={s} initial={id} />
          ) : id === "appearance" ? (
            <>
              <Card
                title="Color theme"
                body="Choose a theme or follow your device setting."
              />
              {["System", "Dark", "Light"].map((label) => (
                <Row
                  key={label}
                  name={
                    s.mode === label.toLowerCase() ? "Check" : "ChevronRight"
                  }
                  label={label}
                  onPress={() =>
                    s.run(() => s.changeTheme(label.toLowerCase()))
                  }
                />
              ))}
            </>
          ) : id === "harnesses" ? (
            s.providers.map((p) => (
              <Card
                key={p.provider}
                title={p.label}
                body={p.models?.map((m) => m.label).join(" · ")}
              />
            ))
          ) : error ? (
            <Card title={error} />
          ) : (
            items.map((item, i) => <Card key={i} {...item} />)
          )}
          {id === "updates" && !!s.update && (
            <View className="gap-3">
              {confirm && (
                <Card
                  title="Install this release?"
                  body="Remote will restart and temporarily disconnect sessions."
                />
              )}
              <Action
                label={confirm ? "Confirm installation" : "Update now"}
                disabled={s.busy}
                onPress={() => {
                  if (!confirm) {
                    setConfirm(true);
                    return;
                  }
                  s.run(async () => {
                    await request(s.origin, "/api/admin/update/apply", "POST", {
                      tag: s.update,
                    });
                    s.setUpdate("");
                    setConfirm(false);
                    setItems([{ title: "Installation started" }]);
                  });
                }}
              />
            </View>
          )}
        </View>
      </ScrollView>
    </View>
  );
}
