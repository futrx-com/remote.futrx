import { Geist_400Regular } from "@expo-google-fonts/geist/400Regular";
import { Geist_500Medium } from "@expo-google-fonts/geist/500Medium";
import { useFonts } from "expo-font";
import { useState } from "react";
import { palette } from "../../../mobile/theme";
import {
  Image,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StatusBar,
  StyleSheet,
  Text,
  TextInput,
  View,
  useColorScheme,
  useWindowDimensions,
} from "react-native";
import Svg, { Path } from "react-native-svg";
import { SafeAreaView } from "react-native-safe-area-context";

const brand = require("../../../public/brand-mark.png");

export default function Screen() {
  const { width } = useWindowDimensions();
  const wide = width >= 900;
  const [sidebar, setSidebar] = useState<boolean | null>(null);
  const [browserOpen, setBrowser] = useState<boolean | null>(null);
  const browser = browserOpen ?? width >= 1100;
  const showSidebar = sidebar ?? wide;
  const [draft, setDraft] = useState("");
  const [focused, setFocused] = useState(false);
  const light = useColorScheme() === "light";
  const theme = light ? palette.light : palette.dark;
  const [fontsLoaded] = useFonts({ Geist_400Regular, Geist_500Medium });
  const regular = fontsLoaded ? "Geist_400Regular" : undefined;
  const medium = fontsLoaded ? "Geist_500Medium" : undefined;
  const canvas = { backgroundColor: theme.canvas };

  return (
    <SafeAreaView style={[styles.shell, canvas]}>
      <StatusBar barStyle={light ? "dark-content" : "light-content"} />
      <KeyboardAvoidingView
        style={styles.shell}
        behavior={Platform.OS === "ios" ? "padding" : undefined}
      >
        <View style={styles.workspace}>
          {showSidebar && (
            <View
              style={[
                styles.sidebar,
                !wide && styles.overlay,
                {
                  backgroundColor: theme.sidebar,
                  borderRightColor: theme.line,
                },
              ]}
            >
              <View style={styles.sidebarHeader}>
                <Image source={brand} style={styles.mark} accessible={false} />
                <Text
                  accessibilityRole="header"
                  style={[
                    styles.brand,
                    { color: theme.bright, fontFamily: medium },
                  ]}
                >
                  Remote
                </Text>
                <Tool
                  name="sidebar"
                  label="Hide sidebar"
                  color={theme.muted}
                  onPress={() => setSidebar(false)}
                />
              </View>
              <Pressable
                accessibilityRole="button"
                onPress={() => {
                  setDraft("");
                  if (!wide) setSidebar(false);
                }}
                style={({ pressed }) => [
                  styles.newChat,
                  pressed && { backgroundColor: theme.tint },
                ]}
              >
                <Icon name="compose" color={theme.bright} />
                <Text
                  style={{
                    color: theme.bright,
                    fontFamily: medium,
                    fontSize: 14,
                  }}
                >
                  New chat
                </Text>
              </Pressable>
              <View
                style={[styles.projectSection, { borderTopColor: theme.line }]}
              >
                <Text
                  style={[
                    styles.sectionLabel,
                    { color: theme.muted, fontFamily: medium },
                  ]}
                >
                  Projects
                </Text>
                <Text
                  style={[
                    styles.sidebarHint,
                    { color: theme.subtle, fontFamily: regular },
                  ]}
                >
                  Connect a workspace to see projects and chats.
                </Text>
              </View>
            </View>
          )}
          <View style={styles.chatPane}>
            <View style={[styles.header, { borderBottomColor: theme.line }]}>
              <View style={styles.headerContent}>
                {!showSidebar && (
                  <Tool
                    name="sidebar"
                    label="Show sidebar"
                    color={theme.muted}
                    onPress={() => setSidebar(true)}
                  />
                )}
                <Icon name="compose" color={theme.muted} />
                <Text
                  accessibilityRole="header"
                  style={[
                    styles.title,
                    { color: theme.bright, fontFamily: medium },
                  ]}
                >
                  New chat
                </Text>
                <Tool
                  name="globe"
                  label={browser ? "Close browser pane" : "Open browser pane"}
                  color={browser ? theme.link : theme.muted}
                  background={browser ? theme.tint : undefined}
                  onPress={() => setBrowser(!browser)}
                />
              </View>
            </View>

            <ScrollView
              contentContainerStyle={styles.emptyState}
              keyboardShouldPersistTaps="handled"
            >
              <Text
                accessibilityRole="header"
                style={[styles.heading, { color: theme.bright }]}
              >
                What’s on your mind?
              </Text>
              <Text
                style={[
                  styles.description,
                  { color: theme.muted, fontFamily: regular },
                ]}
              >
                Draft a prompt for your coding agent.
              </Text>
            </ScrollView>

            <View style={styles.footer}>
              <View
                style={[
                  styles.composer,
                  {
                    backgroundColor: theme.composer,
                    borderColor: focused
                      ? theme.accentBorder
                      : theme.composerEdge,
                    boxShadow: focused
                      ? `0 0 0 3px ${theme.accentRing}, ${theme.shadow}`
                      : theme.shadow,
                  },
                ]}
              >
                <TextInput
                  accessibilityLabel="Chat message"
                  multiline
                  placeholder="Describe what you want to do"
                  placeholderTextColor={theme.subtle}
                  style={[
                    styles.input,
                    { color: theme.bright, fontFamily: regular },
                  ]}
                  onFocus={() => setFocused(true)}
                  onBlur={() => setFocused(false)}
                  value={draft}
                  onChangeText={setDraft}
                />
                <View style={styles.composerFooter}>
                  <Text
                    style={[
                      styles.hint,
                      { color: theme.muted, fontFamily: regular },
                    ]}
                  >
                    Message sending is unavailable in this preview
                  </Text>
                  {draft.length > 0 && (
                    <Pressable
                      accessibilityRole="button"
                      onPress={() => setDraft("")}
                      hitSlop={4}
                      style={({ pressed }) => [
                        styles.clear,
                        pressed && styles.pressed,
                      ]}
                    >
                      <Text
                        style={[
                          styles.clearLabel,
                          { color: theme.link, fontFamily: medium },
                        ]}
                      >
                        Clear draft
                      </Text>
                    </Pressable>
                  )}
                  <View
                    accessible
                    accessibilityRole="button"
                    accessibilityLabel="Send message"
                    accessibilityState={{ disabled: true }}
                    style={[styles.send, { backgroundColor: theme.accent }]}
                  >
                    <Icon name="send" color={theme.onAccent} />
                  </View>
                </View>
              </View>
            </View>
          </View>
          {browser && (
            <View
              style={[
                styles.browserPane,
                !wide && styles.browserOverlay,
                { backgroundColor: theme.canvas, borderLeftColor: theme.line },
              ]}
            >
              <View
                style={[
                  styles.browserHeader,
                  { borderBottomColor: theme.line },
                ]}
              >
                <View
                  style={[styles.browserTitle, { backgroundColor: theme.tint }]}
                >
                  <Icon name="globe" color={theme.bright} />
                  <Text
                    style={{
                      color: theme.bright,
                      fontFamily: medium,
                      fontSize: 14,
                    }}
                  >
                    Browser
                  </Text>
                </View>
                <Tool
                  name="close"
                  label="Close browser"
                  color={theme.muted}
                  onPress={() => setBrowser(false)}
                />
              </View>
              <View style={styles.browserBody}>
                <Icon name="globe" color={theme.subtle} />
                <Text
                  style={[
                    styles.description,
                    { color: theme.muted, fontFamily: regular },
                  ]}
                >
                  Connect a workspace to open its browser.
                </Text>
              </View>
            </View>
          )}
        </View>
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

const iconPaths = {
  sidebar:
    "M3 5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2ZM9 3v18",
  compose:
    "M12 5H5a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-7M15 5l4 4M9 15l4-.8 8-8-4-4-8 8Z",
  globe:
    "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0ZM2 12h20M12 2c5 5 5 15 0 20-5-5-5-15 0-20Z",
  close: "m6 6 12 12M18 6 6 18",
  send: "M12 19V5m-6 6 6-6 6 6",
};

function Icon({
  name,
  color,
}: {
  name: keyof typeof iconPaths;
  color: string;
}) {
  return (
    <Svg width={18} height={18} viewBox="0 0 24 24" accessible={false}>
      <Path
        d={iconPaths[name]}
        fill="none"
        stroke={color}
        strokeWidth={1.6}
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </Svg>
  );
}

function Tool({
  name,
  label,
  color,
  background,
  onPress,
}: {
  name: keyof typeof iconPaths;
  label: string;
  color: string;
  background?: string;
  onPress: () => void;
}) {
  return (
    <Pressable
      accessibilityLabel={label}
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [
        styles.tool,
        { backgroundColor: background },
        pressed && styles.pressed,
      ]}
    >
      <Icon name={name} color={color} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  shell: { flex: 1 },
  workspace: { flex: 1, flexDirection: "row" },
  sidebar: {
    width: 292,
    borderRightWidth: 1,
    paddingHorizontal: 12,
    paddingVertical: 12,
  },
  overlay: {
    position: "absolute",
    left: 0,
    top: 0,
    bottom: 0,
    zIndex: 2,
    maxWidth: "85%",
  },
  sidebarHeader: {
    paddingHorizontal: 9,
    flexDirection: "row",
    alignItems: "center",
    gap: 10,
    minHeight: 40,
  },
  brand: { flex: 1, fontSize: 17 },
  newChat: {
    flexDirection: "row",
    alignItems: "center",
    gap: 12,
    paddingHorizontal: 10,
    minHeight: 42,
    borderRadius: 9,
    marginTop: 10,
  },
  projectSection: {
    marginTop: 16,
    paddingTop: 16,
    paddingHorizontal: 9,
    borderTopWidth: 1,
    gap: 10,
  },
  sectionLabel: { fontSize: 13 },
  sidebarHint: { fontSize: 13, lineHeight: 19 },
  chatPane: { flex: 1, minWidth: 0 },
  tool: {
    width: 36,
    height: 36,
    alignItems: "center",
    justifyContent: "center",
    borderRadius: 8,
  },
  browserPane: { width: "33.333%", maxWidth: 540, borderLeftWidth: 1 },
  browserOverlay: {
    position: "absolute",
    right: 0,
    top: 0,
    bottom: 0,
    zIndex: 3,
    width: "100%",
    maxWidth: "100%",
  },
  browserHeader: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    paddingHorizontal: 12,
    minHeight: 52,
    borderBottomWidth: 1,
  },
  browserTitle: {
    flexDirection: "row",
    alignItems: "center",
    gap: 8,
    paddingVertical: 7,
    paddingHorizontal: 10,
    borderRadius: 9,
  },
  browserBody: {
    flex: 1,
    alignItems: "center",
    justifyContent: "center",
    gap: 12,
    padding: 20,
  },
  send: {
    alignItems: "center",
    justifyContent: "center",
    height: 36,
    width: 36,
    borderRadius: 18,
    opacity: 0.6,
  },
  header: { borderBottomWidth: 1 },
  headerContent: {
    width: "100%",
    alignItems: "center",
    flexDirection: "row",
    gap: 12,
    paddingHorizontal: 14,
    minHeight: 52,
  },
  mark: { width: 24, height: 24, resizeMode: "contain" },
  title: { flex: 1, fontSize: 14 },
  emptyState: {
    flexGrow: 1,
    alignItems: "center",
    justifyContent: "center",
    gap: 10,
    padding: 24,
  },
  heading: {
    fontFamily: Platform.OS === "android" ? "serif" : "Georgia",
    fontSize: 32,
    lineHeight: 38,
    letterSpacing: -1.12,
    textAlign: "center",
  },
  description: { fontSize: 14, lineHeight: 22, textAlign: "center" },
  footer: { width: "100%", maxWidth: 740, alignSelf: "center", padding: 12 },
  composer: {
    borderWidth: 1,
    borderRadius: 22,
    padding: 12,
    gap: 8,
  },
  input: {
    fontSize: 16,
    lineHeight: 26,
    minHeight: 52,
    maxHeight: 144,
    padding: 4,
    textAlignVertical: "top",
    ...Platform.select({ web: { outlineWidth: 0 } }),
  },
  composerFooter: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: 10,
  },
  hint: { flex: 1, fontSize: 12 },
  clear: { paddingHorizontal: 8, minHeight: 36, justifyContent: "center" },
  pressed: { opacity: 0.65 },
  clearLabel: { fontSize: 13 },
});
