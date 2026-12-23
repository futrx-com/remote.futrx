import {
  Modal,
  Platform,
  Pressable,
  View,
  KeyboardAvoidingView,
  useWindowDimensions,
} from "react-native";
import { ProviderIcon } from "@/core/ui/mobile/ProviderIcon";
import { ModelPickerPanel } from "@/modules/chat/ui/mobile/composer/ModelPickerPanel";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";

/** The model picker as a popover above the control that opened it. */
export function ComposerAgentPicker({
  state,
  left,
  bottom,
  close,
}: {
  state: WorkspaceState;
  left: number;
  bottom: number;
  close: () => void;
}) {
  const { width } = useWindowDimensions();
  return (
    <Modal transparent animationType="fade" onRequestClose={close}>
      <KeyboardAvoidingView
        behavior={Platform.OS === "ios" ? "padding" : undefined}
        style={{ flex: 1 }}
      >
        <Pressable
          accessibilityLabel="Dismiss models"
          className="absolute inset-0"
          onPress={close}
        />
        <View
          pointerEvents="box-none"
          className="flex-1 justify-end px-3"
          style={{
            paddingLeft: Math.max(12, Math.min(left, width - 374)),
            paddingBottom: bottom,
          }}
        >
          <ModelPickerPanel state={state} close={close} />
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
}

/** The mark of the agent a chat runs under, for the controls that open it. */
export function AgentMark({ provider }: { provider: string }) {
  return (
    <ProviderIcon provider={provider} className="h-3.5 w-3.5 text-ink-300" />
  );
}
