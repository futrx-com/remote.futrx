import { useEffect, useState } from "react";
import {
  Platform,
  Pressable,
  ScrollView,
  Text,
  TextInput,
  View,
} from "react-native";
import { Search, X } from "@/core/ui/mobile/icons";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { usePersistentStorage } from "@/core/hooks/usePersistentStorage";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";
import { ModelPickerAccountMenu } from "@/modules/chat/ui/mobile/composer/model-picker/ModelPickerAccountMenu";
import { ModelPickerRow } from "@/modules/chat/ui/mobile/composer/model-picker/ModelPickerRow";
import { ModelPickerSources } from "@/modules/chat/ui/mobile/composer/model-picker/ModelPickerSources";

export function ModelPickerPanel({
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
      <ModelPickerSources
        options={s.providerOptions}
        selected={provider}
        onSelect={(value) => {
          select(value);
          setAccount(undefined);
        }}
      />
      <View className="flex-1 px-3">
        <View
          className="flex-row items-center gap-1 border-b h-11"
          style={{ borderColor: t.link }}
        >
          <Search size={16} color={t.muted} />
          <TextInput
            accessibilityLabel="Search models"
            placeholder="Search models…"
            value={query}
            onChangeText={search}
            className="font-sans text-sm flex-1 outline-none"
            placeholderTextColor={t.subtle}
            style={{
              color: t.text,
              ...Platform.select({
                web: { outlineWidth: 0 },
              }),
            }}
          />
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Close models"
            hitSlop={3}
            onPress={close}
            className="w-9 h-10 items-center justify-center active:opacity-60"
          >
            <X size={16} color={t.muted} />
          </Pressable>
        </View>
        <ModelPickerAccountMenu
          accounts={accounts}
          selected={pickedAccount}
          onSelect={setAccount}
        />
        <ScrollView keyboardShouldPersistTaps="handled" className="pt-2">
          {models.map(({ p, model, id }) => (
            <ModelPickerRow
              key={id}
              label={model.label || model.id}
              provider={p.provider}
              providerLabel={p.label}
              selected={s.model === model.id && s.provider === p.provider}
              starred={stars.includes(id)}
              onToggleStar={() => toggle(id)}
              onChoose={() =>
                s.run(async () => {
                  const chosen = await s.choose({
                    provider: p.provider,
                    model: model.id,
                    accountId: provider ? account : undefined,
                  });
                  if (chosen) close();
                })
              }
            />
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
