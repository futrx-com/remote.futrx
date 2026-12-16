import { useRef } from "preact/hooks";
import {
  advanceStreamingTextState,
  type StreamingTextInput,
  type StreamingTextState,
} from "@/modules/chat/services/web/streamingTextState.web.ts";

export function useStreamingTextState(
  input: StreamingTextInput,
): StreamingTextState {
  const state = useRef<StreamingTextState>();
  state.current = advanceStreamingTextState(state.current, input);
  return state.current;
}
