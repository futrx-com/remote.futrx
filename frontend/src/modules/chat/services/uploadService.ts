import { startChatUpload as transportStartChatUpload } from "@/modules/chat/transport/http/uploadApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const startChatUpload: typeof transportStartChatUpload = (...args) =>
  transportStartChatUpload(...args);
