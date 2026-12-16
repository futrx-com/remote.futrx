import { getDocumentAsync } from "expo-document-picker";
import { File } from "expo-file-system";
import { chatAttachmentService as attachments } from "@/modules/chat/services/chatAttachmentService";
import { uploadChatFile } from "@/modules/chat/transport/http/mobile/mobileUploadApi";
import type { WorkspaceState } from "@/modules/workspace/hooks/mobile/useMobileWorkspace";

export async function upload(state: WorkspaceState) {
  const selection = await getDocumentAsync({ base64: false });
  if (selection.canceled) return;
  const asset = selection.assets[0];
  const chat = state.chat ?? (await state.create());
  const name = attachments.uniqueUploadName(
    asset.name,
    Date.now().toString(36),
  );
  const bytes = asset.file
    ? new Uint8Array(await asset.file.arrayBuffer())
    : await new File(asset.uri).bytes();
  await uploadChatFile(
    state.origin,
    chat.id,
    name,
    asset.mimeType ?? "",
    bytes,
  );
  const path = attachments.absoluteUploadPath(
    attachments.basePath(chat, state.projects),
    name,
  );
  state.attach(chat.id, path);
}
