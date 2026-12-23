import { upload, uploadDropped } from "@/modules/chat/services/mobileUpload";

export function useMobileUpload() {
  return { upload, uploadDropped };
}
