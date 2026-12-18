import { useRef } from "react";
import {
  advanceStreamingTextState,
  type StreamingTextInput,
  type StreamingTextState,
} from "@/modules/chat/services/streamingTextState.ts";

export function useStreamingTextState(
  input: StreamingTextInput,
): StreamingTextState {
  const state = useRef<StreamingTextState>(undefined);
  state.current = advanceStreamingTextState(state.current, input);
  return state.current;
}
