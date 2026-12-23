import { useState } from "react";
import { Pressable, Text, View } from "react-native";
import { ChevronDown, Code } from "@/core/ui/mobile/icons";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { useAvailableSkills } from "@/modules/chat/hooks/useAvailableSkills";
import { useMenuAnchor } from "@/modules/chat/hooks/useMenuAnchor";
import {
  AgentMark,
  ComposerAgentPicker,
} from "@/modules/chat/ui/mobile/composer/ComposerAgentPicker";
import { SkillPicker } from "@/modules/chat/ui/mobile/composer/SkillPicker";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";

/** The model and skills buttons, and the pickers they open. */
export function ComposerAgentControls({ state: s }: { state: WorkspaceState }) {
  const t = useTheme();
  const { anchor, open, panelStyle } = useMenuAnchor();
  const [models, showModels] = useState(false);
  const [skillsOpen, showSkills] = useState(false);
  const skills = useAvailableSkills(s.provider, s.projectId);
  const labelStyle = { color: t.muted, fontSize: 12.5 };
  return (
    <View className="flex-row items-center max-w-full">
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Select model"
        accessibilityState={{ expanded: models }}
        className="flex-row items-center h-8 gap-1.5 px-2 shrink"
        onPress={(event) => open(event, () => showModels(true))}
      >
        <AgentMark provider={s.provider} />
        <Text
          numberOfLines={1}
          className="font-medium shrink"
          style={labelStyle}
        >
          {s.modelLabel}
        </Text>
        <ChevronDown size={12} color={t.muted} />
      </Pressable>
      {s.skillsEnabled && (
        <>
          <View
            style={{
              width: 1,
              height: 16,
              marginHorizontal: 5,
              backgroundColor: t.line,
            }}
          />
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Select skills"
            accessibilityState={{ expanded: skillsOpen }}
            className="flex-row items-center h-8 gap-1.5 px-2"
            onPress={(event) => open(event, () => showSkills(true))}
          >
            <Code size={12} color={t.muted} />
            <Text className="font-medium" style={labelStyle}>
              Skills
            </Text>
            <Text
              style={{
                color: t.muted,
                fontSize: 10,
                backgroundColor: t.line,
                paddingHorizontal: 4,
                borderRadius: 4,
              }}
            >
              {skills.skills.length}
            </Text>
            <ChevronDown size={12} color={t.muted} />
          </Pressable>
        </>
      )}
      {models && (
        <ComposerAgentPicker
          state={s}
          left={anchor.left}
          bottom={anchor.bottom}
          close={() => showModels(false)}
        />
      )}
      {skillsOpen && s.skillsEnabled && (
        <SkillPicker
          state={s}
          skills={skills}
          panelStyle={panelStyle("skills")}
          close={() => showSkills(false)}
        />
      )}
    </View>
  );
}
