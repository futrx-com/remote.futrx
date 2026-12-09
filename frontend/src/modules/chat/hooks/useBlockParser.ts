import {
  parseMarkdown,
  parseStreamingMarkdown,
} from "@/modules/chat/services/blockParser.ts";

const blockParser = { parseMarkdown, parseStreamingMarkdown };

export function useBlockParser() {
  return blockParser;
}
