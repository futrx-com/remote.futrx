export const API_RESPONSE_STATUS = {
  noContent: 204,
  unauthorized: 401,
  notFound: 404,
  conflict: 409,
  serviceUnavailable: 503,
} as const;

export const DEFAULT_AUDIT_LOG_LIMIT = 50;
/** Find-in-chat matches per page; the server's maximum. */
export const CHAT_SEARCH_PAGE_LIMIT = 100;
export const DEFAULT_UPLOAD_MEDIA_TYPE = "application/octet-stream";
export const CHAT_STREAM_MESSAGE_TYPES = {
  prompt: "prompt",
  cancel: "cancel",
  interactionResponse: "interaction_response",
} as const;
/** Usage records fetched per drill-down page. */
export const USAGE_RECORD_PAGE_LIMIT = 100;
