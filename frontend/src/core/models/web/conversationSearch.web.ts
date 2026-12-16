import type {
  DATE_FIELD_IDS,
  FACET_IDS,
} from "@/core/constants/web/conversationSearch.web.ts";
import type { MatchSpan } from "@/core/models/web/textMatch.web.ts";

export interface ConversationSearchHit {
  turnId: string;
  itemId: string;
  startSeq: number;
  endSeq: number;
  /** Type of the matching event: "user", "assistant_text", "thinking",
   *  "tool_use_end" and so on. */
  kind: string;
  /** When the matching event was recorded, in Unix milliseconds. */
  t: number;
  /** Plain-text excerpt, with Markdown syntax already removed. */
  text: string;
  /** Matched words in `text`, as UTF-16 offsets. */
  highlights: MatchSpan[];
}

/** A message match from a search across chats. */
export interface ChatSearchHit extends ConversationSearchHit {
  chatId: string;
}

export interface ChatJumpRequest {
  chatId: string;
  /** The search to show in the chat's find bar. */
  query: string;
  hit: ConversationSearchHit;
}

export interface ChatJumpRequestState {
  pending: ChatJumpRequest | null;
  request: (jump: ChatJumpRequest) => void;
  peek: (chatId: string) => ChatJumpRequest | null;
  take: (jump: ChatJumpRequest) => boolean;
}

export type DateField = (typeof DATE_FIELD_IDS)[number];
export type FacetId = (typeof FACET_IDS)[number];
export type FacetSelections = Record<FacetId, string[]>;

export interface WorkspaceSearchSelection {
  facets: FacetSelections;
  dateField: DateField;
  from: number | null;
  to: number | null;
}
