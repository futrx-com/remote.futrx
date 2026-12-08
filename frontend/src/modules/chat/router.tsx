import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";

const ChatPage = lazy(() => import("@/modules/chat/ui/pages/ChatPage.tsx").then((m) => m.ChatPage));

/** What the chat module mounts in the app; combined in app/router.tsx. */
export const chatRouter: ModuleRouter = {
  workspace: [
    { path: "/chats/*", page: ChatPage, fallback: true },
  ],
};
