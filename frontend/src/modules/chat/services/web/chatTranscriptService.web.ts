import { fetchFullTranscriptContent as transportFetchFullTranscriptContent } from "@/modules/chat/transport/http/web/chatTranscriptApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const fetchFullTranscriptContent: typeof transportFetchFullTranscriptContent =
  (...args) => transportFetchFullTranscriptContent(...args);
