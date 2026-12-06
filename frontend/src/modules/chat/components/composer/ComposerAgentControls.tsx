import type { ChatProvider, SelectedSkill } from "@/modules/chat/models/chat.ts";
import type { RegisteredSkill } from "@/modules/chat/models/skill.ts";
import type { AgentAuthProvider } from "@/modules/auth/models/auth.ts";
import type {
  ComposerModelOption,
  ComposerProviderOption,
} from "@/modules/harnesses/models/harnessCapabilities.ts";
import { ComposerAgentPicker } from "@/modules/chat/components/composer/ComposerAgentPicker.tsx";
import { SkillPicker } from "@/modules/chat/components/composer/SkillPicker.tsx";

export function ComposerAgentControls({
  projectId,
  model,
  provider,
  accountId,
  authProviders,
  streaming,
  providerOptions,
  modelOptions,
  modelsLoading,
  modelsRefreshing,
  modelError,
  selectedSkills,
  providerLabel,
  skillsEnabled,
  onSelectSkill,
  onAgentChange,
  onRefreshModels,
}: {
  projectId?: string;
  model: string;
  provider: ChatProvider;
  accountId: string;
  authProviders: readonly AgentAuthProvider[];
  streaming: boolean;
  providerOptions: readonly ComposerProviderOption[];
  modelOptions: readonly ComposerModelOption[];
  modelsLoading: boolean;
  modelsRefreshing: boolean;
  modelError: string;
  selectedSkills: SelectedSkill[];
  providerLabel: string;
  skillsEnabled: boolean;
  onSelectSkill: (skill: RegisteredSkill) => void;
  onAgentChange: (provider: ChatProvider, accountId: string, model: string) => void;
  onRefreshModels: () => Promise<void>;
}) {
  const selectedCount = selectedSkills.length;
  return (
    <div class="codex-composer-agent-controls flex min-w-0 flex-wrap items-center gap-1">
      <ComposerAgentPicker
        provider={provider}
        accountId={accountId}
        model={model}
        authProviders={authProviders}
        streaming={streaming}
        providerOptions={providerOptions}
        modelOptions={modelOptions}
        loading={modelsLoading}
        refreshing={modelsRefreshing}
        error={modelError}
        onChange={onAgentChange}
        onRefresh={onRefreshModels}
      />

      {skillsEnabled && (
        <SkillPicker
          provider={provider}
          providerLabel={providerLabel}
          projectId={projectId}
          selectedCount={selectedCount}
          onSelect={(skill) => onSelectSkill(skill)}
        />
      )}
    </div>
  );
}
