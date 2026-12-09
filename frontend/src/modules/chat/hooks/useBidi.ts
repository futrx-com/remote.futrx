import {
  getTextAlignClass,
  isRtlText,
  hasLtrText,
  splitBidiSegments,
  getTextDirection,
} from "@/modules/chat/services/bidi.ts";

const bidi = {
  getTextAlignClass,
  isRtlText,
  hasLtrText,
  splitBidiSegments,
  getTextDirection,
};

export function useBidi() {
  return bidi;
}
