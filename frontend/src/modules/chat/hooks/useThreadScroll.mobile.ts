import { useEffect, useRef } from "react";
import type {
  NativeScrollEvent,
  NativeSyntheticEvent,
  ScrollView,
  View,
} from "react-native";
import { useScrollFollow } from "@/modules/chat/hooks/useScrollFollow.ts";

/** The scroll behaviour of `useThreadScroll.web.ts`, on a ScrollView. */
export function useThreadScroll(resetKey: string, scrollKey: unknown) {
  const scrollRef = useRef<ScrollView>(null);
  const contentRef = useRef<View>(null);
  const bottomRef = useRef<View>(null);
  const follow = useScrollFollow(resetKey);

  useEffect(() => {
    if (follow.following()) scrollToBottom(false);
  }, [scrollKey]);

  function onScroll(event: NativeSyntheticEvent<NativeScrollEvent>) {
    const { contentOffset, contentSize, layoutMeasurement } = event.nativeEvent;
    follow.update(
      contentSize.height - contentOffset.y - layoutMeasurement.height,
    );
  }

  /** The content grew: follow it unless the reader scrolled away. */
  function onContentSizeChange() {
    if (follow.following()) scrollRef.current?.scrollToEnd({ animated: false });
  }

  /** The reader's own touch releases a held position. */
  function onScrollBeginDrag() {
    follow.release();
  }

  function scrollToBottom(animated: boolean) {
    requestAnimationFrame(() => {
      scrollRef.current?.scrollToEnd({ animated });
    });
  }

  function jumpToBottom() {
    follow.startJump();
    scrollToBottom(true);
  }

  return {
    scrollRef,
    contentRef,
    bottomRef,
    showJump: follow.showJump,
    onScroll,
    onContentSizeChange,
    onScrollBeginDrag,
    jumpToBottom,
    unlockAutoScroll: follow.unlockAutoScroll,
    holdPosition: follow.holdPosition,
    preservePositionOnToggle: follow.preservePositionOnToggle,
  };
}
