import { getDocumentAsync } from "expo-document-picker";
import { File } from "expo-file-system";
import { chatAttachmentService as attachments } from "@/modules/chat/services/chatAttachmentService";
import { uploadChatFile } from "@/modules/chat/transport/mobileUploadApi";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";

type Dropped = {
  name: string;
  type: string;
  arrayBuffer: () => Promise<ArrayBuffer>;
};

type Chat = NonNullable<WorkspaceState["chat"]>;

async function send(
  state: WorkspaceState,
  chat: Chat,
  name: string,
  mimeType: string,
  read: () => Promise<Uint8Array>,
) {
  const unique = attachments.uniqueUploadName(name, Date.now().toString(36));
  await uploadChatFile(state.origin, chat.id, unique, mimeType, await read());
  const path = attachments.absoluteUploadPath(
    attachments.basePath(chat, state.projects),
    unique,
  );
  state.attach(chat.id, path);
}

// A new chat is created once, then every file of the batch goes into it.
async function target(state: WorkspaceState) {
  return state.chat ?? (await state.create());
}

export async function upload(state: WorkspaceState) {
  const selection = await getDocumentAsync({ base64: false, multiple: true });
  if (selection.canceled || !selection.assets.length) return;
  const chat = await target(state);
  for (const asset of selection.assets)
    await send(state, chat, asset.name, asset.mimeType ?? "", async () =>
      asset.file
        ? new Uint8Array(await asset.file.arrayBuffer())
        : await new File(asset.uri).bytes(),
    );
}

/** Files dropped onto the composer, where the platform allows dropping. */
export async function uploadDropped(state: WorkspaceState, files: Dropped[]) {
  if (!files.length) return;
  const chat = await target(state);
  for (const file of files)
    await send(
      state,
      chat,
      file.name,
      file.type,
      async () => new Uint8Array(await file.arrayBuffer()),
    );
}
