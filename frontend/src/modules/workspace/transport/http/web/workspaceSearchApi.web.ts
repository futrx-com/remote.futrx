import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import { FACET_IDS } from "@/core/constants/web/conversationSearch.web.ts";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type { FacetSelections } from "@/core/models/web/conversationSearch.web.ts";
import type {
  SearchHit,
  SearchOutcome,
  WorkspaceSearchOutcome,
  WorkspaceSearchRequest,
} from "@/modules/workspace/models/web/search.web.ts";

interface WorkspaceSearchHitPayload extends Omit<SearchHit, "doc"> {
  chat: ChatMeta;
  project: ProjectMeta | null;
}

interface WorkspaceSearchPayload {
  hits: WorkspaceSearchHitPayload[];
  counts: Record<(typeof FACET_IDS)[number], Record<string, number>>;
  facetValues: FacetSelections;
  counted: boolean;
  total: number;
}

export async function searchWorkspace(
  body: WorkspaceSearchRequest,
): Promise<WorkspaceSearchOutcome> {
  const result = await requestJson<WorkspaceSearchPayload>(
    "POST",
    API_ROUTES.chats.searchMetadata,
    body,
  );
  const counts: SearchOutcome["counts"] = {
    project: new Map(),
    provider: new Map(),
    model: new Map(),
    mode: new Map(),
    status: new Map(),
    effort: new Map(),
    tier: new Map(),
    skill: new Map(),
  };
  for (const id of FACET_IDS)
    counts[id] = new Map(Object.entries(result.counts[id]));
  return {
    counted: result.counted,
    facetValues: result.facetValues,
    total: result.total,
    counts,
    hits: result.hits.map(({ chat, project, ...match }) => ({
      ...match,
      doc: {
        chat,
        project,
        folded: [],
        unread: (chat.lastMessageAt || 0) > (chat.lastReadAt || 0),
      },
    })),
  };
}
