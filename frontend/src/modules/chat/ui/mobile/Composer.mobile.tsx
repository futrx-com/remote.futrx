import { useEffect, useState } from "react";
import {
  Pressable,
  Text,
  TextInput,
  ScrollView,
  View,
  Platform,
  Modal,
  useWindowDimensions,
  Dimensions,
  KeyboardAvoidingView,
} from "react-native";
import { usePersistentStorage } from "@/core/hooks/usePersistentStorage";
import { Tool, Icon, useTheme } from "@/core/ui/mobile/Controls";
import type { WorkspaceState } from "@/modules/workspace/hooks/mobile/useMobileWorkspace";
import { useMobileUpload } from "@/modules/chat/hooks/mobile/useMobileUpload";
const logo = (name?: string) =>
  name === "codex" ? "Codex" : name === "claude" ? "Claude" : "Boxes";

function Picker({
  state: s,
  close,
}: {
  state: WorkspaceState;
  close: () => void;
}) {
  const t = useTheme();
  const storage = usePersistentStorage();
  const [provider, select] = useState<string>(s.provider);
  const [account, setAccount] = useState<string>();
  const option = s.providerOptions.find((item) => item.value === provider);
  const accounts = s.accountsFor(provider);
  const pickedAccount = account ?? s.accountFor(provider);
  const [query, search] = useState("");
  const [stars, save] = useState<string[]>([]);
  const key = "remote.favorites." + s.origin + "." + s.session?.email;
  useEffect(() => {
    storage
      .getItem(key)
      .then((raw) => {
        if (raw) save(JSON.parse(raw));
      })
      .catch(() => {});
  }, [key]);
  function toggle(id: string) {
    const next = stars.includes(id)
      ? stars.filter((item) => item !== id)
      : [...stars, id];
    save(next);
    void storage.setItem(key, JSON.stringify(next)).catch(() => {});
  }
  const models = s.providers
    .flatMap((p) =>
      (p.models ?? []).map((model) => ({
        model,
        p,
        id: p.provider + "/" + model.id,
      })),
    )
    .filter(
      ({ p, model, id }) =>
        !model.hidden &&
        s.providerOptions.some(
          (item) => item.value === p.provider && !item.disabled,
        ) &&
        (provider ? p.provider === provider : stars.includes(id)) &&
        (model.label + " " + model.id + " " + p.label)
          .toLowerCase()
          .includes(query.toLowerCase()),
    );
  return (
    <View
      className="w-full max-w-[362px] mb-2 border rounded-xl flex-row overflow-hidden h-[344px] max-h-[85%]"
      style={{ backgroundColor: t.canvas, borderColor: t.composerEdge }}
    >
      <ScrollView
        className="border-r max-w-[46px]"
        style={{ borderColor: t.line }}
        keyboardShouldPersistTaps="handled"
      >
        {[{ value: "", label: "Favorites" }, ...s.providerOptions].map((p) => (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={p.label}
            key={p.value}
            className="h-11 items-center justify-center"
            onPress={() => {
              select(p.value);
              setAccount(undefined);
            }}
          >
            <Icon
              name={p.value ? logo(p.value) : "Star"}
              size={20}
              color={t.bright}
            />
            {provider === p.value && (
              <View
                className="absolute right-0 w-1 h-5 rounded-l"
                style={{ backgroundColor: "#306eff" }}
              />
            )}
          </Pressable>
        ))}
      </ScrollView>
      <View className="flex-1 px-3">
        <View
          className="flex-row items-center gap-1 border-b h-11"
          style={{ borderColor: t.link }}
        >
          <Icon name="Search" />
          <TextInput
            accessibilityLabel="Search models"
            placeholder="Search models…"
            value={query}
            onChangeText={search}
            className="font-sans text-sm flex-1"
            placeholderTextColor={t.subtle}
            style={{
              color: t.text,
              ...Platform.select({ web: { outlineWidth: 0 } }),
            }}
          />
          <Tool name="X" label="Close models" onPress={close} />
        </View>
        {accounts.length > 1 && (
          <View className="flex-row flex-wrap py-1">
            {accounts.map((a) => (
              <Pressable
                key={a.id}
                onPress={() => setAccount(a.id)}
                className="p-2 rounded-lg"
                style={{
                  backgroundColor: pickedAccount === a.id ? t.tint : undefined,
                }}
              >
                <Text className="font-medium text-xs" style={{ color: t.text }}>
                  {a.label}
                </Text>
              </Pressable>
            ))}
          </View>
        )}
        <ScrollView keyboardShouldPersistTaps="handled" className="pt-2">
          {models.map(({ p, model, id }) => (
            <View
              key={id}
              className="flex-row items-center rounded-md px-2 min-h-[48px]"
              style={{
                backgroundColor:
                  s.model === model.id && s.provider === p.provider
                    ? t.tint
                    : undefined,
              }}
            >
              <Pressable
                className="flex-1 gap-1 py-1"
                onPress={() =>
                  s.run(async () => {
                    const chosen = await s.choose({
                      provider: p.provider,
                      model: model.id,
                      accountId: provider ? account : undefined,
                    });
                    if (chosen) close();
                  })
                }
              >
                <Text
                  className="font-medium text-[13px]"
                  style={{ color: t.bright }}
                >
                  {model.label || model.id}
                </Text>
                <View className="flex-row items-center gap-1">
                  <Icon name={logo(p.provider)} size={12} />
                  <Text
                    className="font-sans text-xs"
                    style={{ color: t.muted }}
                  >
                    {p.label}
                  </Text>
                </View>
              </Pressable>
              <Tool
                name={stars.includes(id) ? "Check" : "Star"}
                label={"Favorite " + model.label}
                onPress={() => toggle(id)}
              />
            </View>
          ))}
          {option?.disabledReason ? (
            <Text className="font-sans text-sm p-3" style={{ color: t.muted }}>
              {option.disabledReason}
            </Text>
          ) : (
            !models.length && (
              <Text
                className="font-sans text-sm p-3"
                style={{ color: t.muted }}
              >
                No matching models
              </Text>
            )
          )}
        </ScrollView>
      </View>
    </View>
  );
}
export function Composer({ state: s }: { state: WorkspaceState }) {
  const upload = useMobileUpload();
  const t = useTheme();
  const { width } = useWindowDimensions();
  const desktop = width >= 768;
  const [anchor, setAnchor] = useState({ left: 12, bottom: 132 });
  const [picker, show] = useState(false);
  const [focus, setFocus] = useState(false);
  const disabled =
    s.busy ||
    !s.loaded ||
    (!!s.active && !s.ready) ||
    (!s.running && !s.draft.trim());
  return (
    <View
      className="mx-3 mb-1.5 rounded-[22px] border px-3 pt-2.5 pb-2"
      style={{
        backgroundColor: t.composer,
        borderColor: focus ? t.accentBorder : t.composerEdge,
        boxShadow: t.shadow,
      }}
    >
      {picker && (
        <Modal
          transparent
          animationType="fade"
          onRequestClose={() => show(false)}
        >
          <KeyboardAvoidingView
            behavior={Platform.OS === "ios" ? "padding" : undefined}
            style={{ flex: 1 }}
          >
            <Pressable
              accessibilityLabel="Dismiss models"
              className="absolute inset-0"
              onPress={() => show(false)}
            />
            <View
              pointerEvents="box-none"
              className="flex-1 justify-end px-3"
              style={{ paddingLeft: anchor.left, paddingBottom: anchor.bottom }}
            >
              <Picker state={s} close={() => show(false)} />
            </View>
          </KeyboardAvoidingView>
        </Modal>
      )}
      <TextInput
        multiline
        numberOfLines={desktop ? 1 : 2}
        accessibilityLabel="Chat message"
        placeholder="Describe what you want to do"
        placeholderTextColor={t.subtle}
        value={s.draft}
        onChangeText={s.setDraft}
        onFocus={() => setFocus(true)}
        onBlur={() => setFocus(false)}
        className="font-sans text-base leading-[26px] min-h-[52px] max-h-[220px] p-1.5"
        style={{
          color: t.text,
          textAlignVertical: "top",
          ...Platform.select({ web: { outlineWidth: 0 } }),
        }}
      />
      <View className="flex-row items-center gap-1.5 pt-1.5">
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Select model"
          accessibilityState={{ expanded: picker }}
          className="flex-row items-center flex-1 h-8 gap-1.5 px-2"
          onPress={(event) => {
            event.currentTarget.measureInWindow((x, y) => {
              setAnchor({
                left: Math.max(12, x - 12),
                bottom: Math.max(
                  12,
                  Dimensions.get("window").height - y + (desktop ? 66 : 76),
                ),
              });
              show(true);
            });
          }}
        >
          <Icon name={logo(s.provider)} size={14} />
          <Text
            numberOfLines={1}
            className={
              desktop
                ? "shrink font-medium text-[13px]"
                : "flex-1 font-medium text-xs"
            }
            style={{ color: t.muted }}
          >
            {s.summary}
          </Text>
          <Icon name="ChevronDown" size={12} />
        </Pressable>
        <Tool
          name="Paperclip"
          label="Attach file"
          size={18}
          disabled={s.busy || !s.loaded}
          onPress={() => s.run(() => upload(s))}
        />
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={s.running ? "Stop" : "Send message"}
          disabled={disabled}
          className="w-9 h-9 items-center justify-center rounded-full"
          style={{ backgroundColor: t.accent, opacity: disabled ? 0.48 : 1 }}
          onPress={() => s.run(s.send)}
        >
          <Icon
            name={s.running ? "Square" : "ArrowUp"}
            size={18}
            color={t.onAccent}
          />
        </Pressable>
      </View>
    </View>
  );
}
