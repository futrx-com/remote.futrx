export type AgentTool = {
  id: string;
  name: string;
  status: string;
  isError: boolean;
  input?: unknown;
  output?: string;
  outputRef?: string;
  outputBytes?: number;
  startedAt?: number;
  completedAt?: number;
  durationMs?: number;
};

export interface BackgroundTask {
  id: string;
  kind: "subagent" | "shell" | "task";
  title: string;
  status: "running" | "completed" | "failed" | "stopped" | "unknown";
  startedAt: number;
  endedAt?: number;
  details: string;
  tools?: AgentTool[];
  earlier?: boolean;
  toolUseId?: string;
}
export interface BackgroundActivity {
  tasks: BackgroundTask[];
  waiting: boolean;
}
