import { useEffect, useRef } from "react";
import { useScrollFollow } from "@/modules/chat/hooks/useScrollFollow.ts";

export function useThreadScroll(resetKey: string, scrollKey: unknown) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const contentRef = useRef<HTMLDivElement>(null);
  const bottomRef = useRef<HTMLDivElement>(null);
  const follow = useScrollFollow(resetKey);

  useEffect(() => {
    // ResizeObserver follows the visible content as a block opens. Stream
    // events can arrive without changing its height; scheduling a second
    // scroll for every event makes the viewport chase stale positions.
    if (!follow.following() || typeof ResizeObserver !== "undefined") return;
    scrollToBottom("auto");
  }, [scrollKey]);

  useEffect(() => {
    const content = contentRef.current;
    if (!content || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(() => {
      const element = scrollRef.current;
      if (follow.following() && element)
        element.scrollTop = element.scrollHeight;
    });
    observer.observe(content);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    const element = scrollRef.current;
    if (!element) return;
    const release = () => {
      if (follow.release()) onScroll();
    };
    element.addEventListener("wheel", release, { passive: true });
    element.addEventListener("touchstart", release, { passive: true });
    element.addEventListener("keydown", release);
    element.addEventListener("pointerdown", release);
    return () => {
      element.removeEventListener("wheel", release);
      element.removeEventListener("touchstart", release);
      element.removeEventListener("keydown", release);
      element.removeEventListener("pointerdown", release);
    };
  }, []);

  function onScroll() {
    const element = scrollRef.current;
    if (!element) return;
    follow.update(
      element.scrollHeight - element.scrollTop - element.clientHeight,
    );
  }

  function scrollToBottom(behavior: ScrollBehavior) {
    requestAnimationFrame(() => {
      bottomRef.current?.scrollIntoView({ block: "end", behavior });
    });
  }

  function jumpToBottom() {
    follow.startJump();
    scrollToBottom("smooth");
    // A jump that starts at the end may produce no scroll event.
    requestAnimationFrame(onScroll);
  }

  function preservePositionOnToggle() {
    follow.preservePositionOnToggle();
    requestAnimationFrame(onScroll);
  }

  return {
    scrollRef,
    contentRef,
    bottomRef,
    showJump: follow.showJump,
    onScroll,
    jumpToBottom,
    unlockAutoScroll: follow.unlockAutoScroll,
    holdPosition: follow.holdPosition,
    preservePositionOnToggle,
  };
}
