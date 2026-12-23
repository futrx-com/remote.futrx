import { Pressable, Text, View } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { Ico } from "@/core/ui/mobile/Ico";
import { ProjectIcon } from "@/core/ui/mobile/ProjectIcon";
import { ProjectStatusDot } from "@/modules/projects/ui/mobile/ProjectStatusDot";
import type { ProjectStatus } from "@/modules/projects/models/project";

function HeaderButton({
  name,
  label,
  onPress,
  disabled = false,
}: {
  name: "Menu" | "Search";
  label: string;
  onPress: () => void;
  disabled?: boolean;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      disabled={disabled}
      hitSlop={3}
      onPress={onPress}
      className="h-10 w-9 items-center justify-center active:opacity-60"
      style={{ opacity: disabled ? 0.48 : 1 }}
    >
      <Ico name={name} className="h-4 w-4 text-ink-300" />
    </Pressable>
  );
}

/**
 * Where you are, then what you are looking at: the menu button, the project
 * and chat title, and find. The same parts as web's header; the actions to
 * the right of it are the workspace's.
 */
export function ThreadHeader({
  title,
  projectName,
  projectStatus,
  hasProject,
  wide,
  showMenu,
  canFind,
  onMenu,
  onTitle,
  onFind,
}: {
  title: string;
  projectName?: string;
  projectStatus?: ProjectStatus;
  /** The chat belongs to a project; a new chat does not yet. */
  hasProject: boolean;
  /** Room for the project's name beside the title. */
  wide: boolean;
  showMenu: boolean;
  canFind: boolean;
  onMenu: () => void;
  onTitle: () => void;
  onFind: () => void;
}) {
  const t = useTheme();
  return (
    <View
      className="min-h-[56px] flex-row items-center gap-2 px-3.5"
      style={wide ? { flex: 1, minWidth: 0, paddingHorizontal: 20 } : undefined}
    >
      {showMenu && (
        <HeaderButton name="Menu" label="Open chats" onPress={onMenu} />
      )}
      <Pressable
        disabled={wide}
        onPress={onTitle}
        className="min-h-11 flex-1 flex-row items-center gap-2"
      >
        {hasProject ? (
          <ProjectIcon />
        ) : (
          <Ico name="Compose" className="h-[18px] w-[18px] text-ink-300" />
        )}
        {wide && projectName && (
          <>
            <Text
              numberOfLines={1}
              className="font-sans text-sm"
              style={{ maxWidth: "40%", color: t.muted }}
            >
              {projectName}
            </Text>
            {projectStatus && projectStatus !== "running" && (
              <ProjectStatusDot status={projectStatus} />
            )}
            <Text className="font-sans text-sm" style={{ color: t.muted }}>
              /
            </Text>
          </>
        )}
        <Text
          numberOfLines={1}
          className="flex-1 font-medium text-sm"
          style={{ color: t.bright }}
        >
          {title}
        </Text>
      </Pressable>
      <HeaderButton
        name="Search"
        label="Find in chat"
        disabled={!canFind}
        onPress={onFind}
      />
    </View>
  );
}
