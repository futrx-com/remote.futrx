import { useEffect, useState } from "react";
import { View } from "react-native";
import { BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { MAX_DISPLAY_NAME_LENGTH } from "@/modules/users/constants/user-roles.ts";

/** What the signed-in user is called in chats, instead of their email. */
export function DisplayNameSettings({
  email,
  current,
  onSave,
}: {
  email: string;
  /** The saved name; undefined while it loads. */
  current?: string;
  onSave: (name: string) => Promise<void>;
}) {
  const [name, setName] = useState(current ?? "");
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string>();

  useEffect(() => setName(current ?? ""), [current]);

  const edit = (value: string) => {
    setSaved(false);
    setName(value);
  };

  const unchanged = current === undefined || name.trim() === current;

  const submit = async () => {
    if (unchanged || saving) return;
    setSaving(true);
    setSaved(false);
    setError(undefined);
    try {
      await onSave(name);
      setSaved(true);
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div className="flex items-start gap-3 border-b border-line px-4 py-3">
        <Div className="mt-0.5 h-8 w-8 flex-none items-center justify-center rounded-control bg-tint">
          <Ico name="Users" className="h-4 w-4 text-ink-300" />
        </Div>
        <View className="min-w-0 flex-1">
          <Span
            accessibilityRole="header"
            className="text-[14.5px] font-semibold text-ink-50"
          >
            Your name
          </Span>
          <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
            Shown under your messages instead of your email.
          </Span>
        </View>
      </Div>
      <Div className="space-y-2 p-4">
        <Input
          value={name}
          placeholder={email}
          maxLength={MAX_DISPLAY_NAME_LENGTH}
          editable={current !== undefined}
          onChangeText={edit}
          onSubmitEditing={() => void submit()}
          accessibilityLabel="Your name"
          autoComplete="name"
          className="h-10 min-w-0 rounded-md border border-line bg-inset px-3 text-[13px] text-ink-50"
        />
        <Button
          disabled={unchanged || saving}
          onClick={() => void submit()}
          className={`${BTN_PRIMARY} h-8 justify-center px-2.5 text-[13px] font-medium`}
        >
          {saving && <Ico name="Loader" className="h-3.5 w-3.5" />}
          <Span>Save</Span>
        </Button>
        {error ? (
          <Span accessibilityRole="alert" className="text-xs text-accent-red">
            {error}
          </Span>
        ) : saved ? (
          <Span
            accessibilityLiveRegion="polite"
            className="text-xs text-accent-green"
          >
            Name saved
          </Span>
        ) : null}
      </Div>
    </Div>
  );
}
