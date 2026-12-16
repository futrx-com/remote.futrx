import {
  parseMarkdown,
  parseStreamingMarkdown,
} from "@/modules/chat/services/web/blockParser.web.ts";

const blockParser = { parseMarkdown, parseStreamingMarkdown };

export function useBlockParser() {
  return blockParser;
}
