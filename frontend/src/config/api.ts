export const API_RESPONSE_STATUS = {
  noContent: 204,
  unauthorized: 401,
  notFound: 404,
  conflict: 409,
  serviceUnavailable: 503,
} as const;

export const DEFAULT_CHAT_HISTORY_COMMIT_LIMIT = 100;
export const DEFAULT_AUDIT_LOG_LIMIT = 50;
/** Complete conversation turns fetched on the first chat load. */
export const CHAT_INITIAL_TRANSCRIPT_TURN_LIMIT = 10;
/** Complete conversation turns fetched on each older-history page. */
export const CHAT_TRANSCRIPT_TURN_PAGE_LIMIT = 20;
/** Turns loaded on each side of a message that find jumps to. */
export const CHAT_JUMP_CONTEXT_TURNS = 10;
/** Find-in-chat matches per page; the server's maximum. */
export const CHAT_SEARCH_PAGE_LIMIT = 100;
export const DIRTY_WORKING_TREE_FALLBACK_MESSAGE = "dirty working tree";
export const DEFAULT_UPLOAD_MEDIA_TYPE = "application/octet-stream";
export const CHAT_STREAM_MESSAGE_TYPES = {
  prompt: "prompt",
  queuePrompt: "queue_prompt",
  removeQueuedPrompt: "remove_queued_prompt",
  resumePromptQueue: "resume_prompt_queue",
  cancel: "cancel",
	interactionResponse: "interaction_response",
} as const;
/** Usage records fetched per drill-down page. */
export const USAGE_RECORD_PAGE_LIMIT = 100;
