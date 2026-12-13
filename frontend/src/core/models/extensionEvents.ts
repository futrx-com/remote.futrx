export interface ExtensionEventCatalog {
  uploadCompleted: "upload.completed";
  chatRunFinished: "chat.run.finished";
}

export type ExtensionEventName =
  ExtensionEventCatalog[keyof ExtensionEventCatalog];

/**
 * One finished chat attachment. The paths are the container's, because that is
 * what an extension's backend acts on and what the prompt hands the agent.
 */
export interface CompletedUpload {
  chatId: string;
  /** Set for a project chat; absent for one that is not in a project. */
  projectId?: string;
  /** The unique name the upload was stored under, not the name shown on screen. */
  fileName: string;
  /** The directory holding it, e.g. `/workspace/.uploads`. */
  directory: string;
  /** `directory/fileName`, the path the prompt gives the agent. */
  path: string;
  size: number;
}

/** The upload a handler is given, and the way it takes the attachment over. */
export interface UploadCompletedEvent extends CompletedUpload {
  /**
   * Take over the attachment. Call this synchronously from the handler with
   * the work you are starting.
   *
   * The composer will not send until every claim settles, because the prompt
   * cannot name a file that is still being moved. A claim resolving with a
   * string replaces the path the prompt gives the agent — resolve with one
   * only once the file is actually readable there. A claim that rejects, or
   * resolves with nothing, leaves the attachment exactly as it is.
   */
  claim: (work: Promise<string | void>) => void;
}

/**
 * An agent run in the chat open in this tab stopped streaming. It carries no
 * outcome: a run that failed or was stopped can have changed the workspace
 * just as much as one that succeeded.
 */
export interface ChatRunFinishedEvent {
  chatId: string;
  /** Set for a project chat; absent for one that is not in a project. */
  projectId?: string;
  /** The chat's working directory, when the chat reports one. */
  cwd?: string;
}

export interface ExtensionEventMap {
  "upload.completed": UploadCompletedEvent;
  "chat.run.finished": ChatRunFinishedEvent;
}

export type ExtensionEventHandler<Name extends ExtensionEventName> = (
  payload: ExtensionEventMap[Name],
) => void;
