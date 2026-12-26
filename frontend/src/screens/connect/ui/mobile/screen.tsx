import { palette } from "@/styles/theme";
import {
  ActivityIndicator,
  Image,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";

const theme = palette.dark;

/** Asks which Remote server to open, before signing in to it. */
export default function ConnectScreen({
  address,
  onChangeAddress,
  onConnect,
  connecting,
  error,
}: {
  address: string;
  onChangeAddress: (address: string) => void;
  onConnect: () => void;
  connecting: boolean;
  error: string;
}) {
  return (
    <SafeAreaView style={styles.shell}>
      <ScrollView
        contentContainerStyle={styles.center}
        keyboardShouldPersistTaps="handled"
      >
        <View className="w-full max-w-sm gap-5 py-6">
          <View className="items-center gap-1.5">
            <Image
              source={require("../../../../../public/brand-mark.png")}
              style={{ width: 40, height: 40, marginBottom: 6 }}
              accessibilityIgnoresInvertColors
            />
            <Text accessibilityRole="header" style={styles.title}>
              Connect to Remote
            </Text>
            <Text style={styles.description}>
              Enter your Remote server address or a chat link.
            </Text>
          </View>

          <View className="gap-3">
            <View className="gap-1.5">
              <Text style={styles.label}>Remote URL</Text>
              <TextInput
                accessibilityLabel="Remote URL"
                keyboardType="url"
                autoComplete="off"
                autoCapitalize="none"
                autoCorrect={false}
                editable={!connecting}
                placeholder="https://remote.example.com"
                placeholderTextColor={theme.subtle}
                style={styles.input}
                value={address}
                onChangeText={onChangeAddress}
                onSubmitEditing={onConnect}
              />
            </View>
            <Pressable
              accessibilityRole="button"
              disabled={connecting}
              onPress={onConnect}
              style={({ pressed }) => [
                styles.button,
                (pressed || connecting) && styles.dim,
              ]}
            >
              {connecting && (
                <ActivityIndicator size="small" color={theme.onAccent} />
              )}
              <Text style={styles.buttonLabel}>Continue</Text>
            </Pressable>
          </View>

          {!!error && (
            <Text accessibilityRole="alert" style={styles.error}>
              {error}
            </Text>
          )}
        </View>
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  shell: { flex: 1, backgroundColor: theme.app },
  center: {
    flexGrow: 1,
    justifyContent: "center",
    alignItems: "center",
    padding: 20,
  },
  title: {
    color: theme.bright,
    fontSize: 24,
    lineHeight: 32,
    fontFamily: "Geist_600SemiBold",
    letterSpacing: -0.6,
    textAlign: "center",
  },
  description: {
    fontFamily: "Geist_400Regular",
    color: theme.muted,
    fontSize: 14,
    lineHeight: 23,
    textAlign: "center",
  },
  label: {
    fontFamily: "Geist_400Regular",
    color: theme.muted,
    fontSize: 12,
    lineHeight: 16,
  },
  input: {
    fontFamily: "Geist_400Regular",
    height: 44,
    borderRadius: 6,
    backgroundColor: theme.surface,
    borderWidth: 1,
    borderColor: theme.line,
    color: theme.bright,
    paddingHorizontal: 12,
    fontSize: 14,
  },
  button: {
    minHeight: 44,
    borderRadius: 6,
    flexDirection: "row",
    justifyContent: "center",
    alignItems: "center",
    paddingHorizontal: 16,
    gap: 8,
    backgroundColor: theme.accent,
  },
  dim: { opacity: 0.6 },
  buttonLabel: {
    color: theme.onAccent,
    fontSize: 14,
    fontFamily: "Geist_500Medium",
  },
  error: {
    fontFamily: "Geist_400Regular",
    color: theme.error,
    backgroundColor: theme.errorSurface,
    borderRadius: 8,
    padding: 12,
    fontSize: 12,
    lineHeight: 19,
  },
});
