export type SelfUpdateKind = "application" | "infrastructure";

export interface SelfUpdateReleaseNotes {
  tag: string;
  body?: string;
}

export interface SelfUpdateCheck {
  checkedAt: number;
  latestTag?: string;
  updateAvailable: boolean;
  blockedReason?: string;
  updateKind?: SelfUpdateKind;
  error?: string;
}

export interface SelfUpdateRun {
  state: "running" | "succeeded" | "failed";
  target: string;
  updateKind?: SelfUpdateKind;
  startedAt: number;
  startedBy?: string;
  finishedAt?: number;
  exitCode?: number;
  log?: string;
  logUpdatedAt?: number;
  progress?: SelfUpdateProgress;
}

export interface SelfUpdateProgress {
  phase: string;
  message: string;
  completed?: number;
  total?: number;
  currentItem?: string;
  updatedAt: number;
  setupFailures?: string[];
}

export interface SelfUpdateStatus {
  currentVersion: string;
  lastCheck?: SelfUpdateCheck | null;
  run?: SelfUpdateRun | null;
}
