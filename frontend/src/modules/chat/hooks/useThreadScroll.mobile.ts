import { useEffect, useRef, useState } from "react";
import type {
  NativeScrollEvent,
  NativeSyntheticEvent,
  ScrollView,
  View,
} from "react-native";

/** The scroll behaviour of `useThreadScroll.web.ts`, on a ScrollView. */
export function useThreadScroll(resetKey: string, scrollKey: unknown) {
  const scrollRef = useRef<ScrollView>(null);
  const contentRef = useRef<View>(null);
  const bottomRef = useRef<View>(null);
  const userScrolledRef = useRef(false);
  // Set by a jump to an older message. Programmatic scrolls can pass near the
  // bottom while history loads, so only the user's own scrolling releases it.
  const heldRef = useRef(false);
  const jumpingRef = useRef(false);
  const [showJump, setShowJump] = useState(false);

  useEffect(() => {
    unlockAutoScroll();
    setShowJump(false);
  }, [resetKey]);

  useEffect(() => {
    if (!userScrolledRef.current) scrollToBottom(false);
  }, [scrollKey]);

  function onScroll(event: NativeSyntheticEvent<NativeScrollEvent>) {
    const { contentOffset, contentSize, layoutMeasurement } = event.nativeEvent;
    const nearBottom =
      !heldRef.current &&
      contentSize.height - contentOffset.y - layoutMeasurement.height < 96;
    // Intermediate animated-scroll frames are still far from the latest message.
    if (jumpingRef.current && !nearBottom) return;
    jumpingRef.current = false;
    userScrolledRef.current = !nearBottom;
    setShowJump((current) => (current === !nearBottom ? current : !nearBottom));
  }

  /** The content grew: follow it unless the reader scrolled away. */
  function onContentSizeChange() {
    if (!userScrolledRef.current)
      scrollRef.current?.scrollToEnd({ animated: false });
  }

  /** The reader's own touch releases a held position. */
  function onScrollBeginDrag() {
    heldRef.current = false;
    if (jumpingRef.current) jumpingRef.current = false;
  }

  function scrollToBottom(animated: boolean) {
    requestAnimationFrame(() => {
      scrollRef.current?.scrollToEnd({ animated });
    });
  }

  function unlockAutoScroll() {
    jumpingRef.current = false;
    heldRef.current = false;
    userScrolledRef.current = false;
  }

  /** Stop following the bottom, as a user scrolling up does, before a jump
   *  moves the thread to an older message. */
  function holdPosition() {
    jumpingRef.current = false;
    heldRef.current = true;
    userScrolledRef.current = true;
    setShowJump(true);
  }

  /** Let the work log resize before checking whether the end is still visible. */
  function preservePositionOnToggle() {
    jumpingRef.current = false;
    userScrolledRef.current = true;
  }

  function jumpToBottom() {
    unlockAutoScroll();
    jumpingRef.current = true;
    setShowJump(false);
    scrollToBottom(true);
  }

  return {
    scrollRef,
    contentRef,
    bottomRef,
    showJump,
    onScroll,
    onContentSizeChange,
    onScrollBeginDrag,
    jumpToBottom,
    unlockAutoScroll,
    holdPosition,
    preservePositionOnToggle,
  };
}
