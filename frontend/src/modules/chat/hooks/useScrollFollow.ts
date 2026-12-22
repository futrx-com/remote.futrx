import { useEffect, useRef, useState } from "react";

/** How far from the end still counts as reading the latest message. */
const NEAR_BOTTOM = 96;

/**
 * When a thread follows its newest message and when it lets go. The platform
 * hooks own the scrolling itself and report the reader's distance from the
 * end; this holds the rules both share.
 */
export function useScrollFollow(resetKey: string) {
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

  /** Whether new content should carry the view to the end. */
  function following() {
    return !userScrolledRef.current;
  }

  /** A scroll happened this far from the end. */
  function update(distanceFromEnd: number) {
    const nearBottom = !heldRef.current && distanceFromEnd < NEAR_BOTTOM;
    // Intermediate animated-scroll frames are still far from the latest message.
    if (jumpingRef.current && !nearBottom) return;
    jumpingRef.current = false;
    userScrolledRef.current = !nearBottom;
    setShowJump((current) => (current === !nearBottom ? current : !nearBottom));
  }

  /**
   * The reader's own input releases a held position. Returns whether a jump to
   * the end was still under way, which the platform may want to re-measure.
   */
  function release() {
    heldRef.current = false;
    const wasJumping = jumpingRef.current;
    jumpingRef.current = false;
    return wasJumping;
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

  /** Begin a jump to the latest message; the platform then does the scrolling. */
  function startJump() {
    unlockAutoScroll();
    jumpingRef.current = true;
    setShowJump(false);
  }

  return {
    showJump,
    following,
    update,
    release,
    unlockAutoScroll,
    holdPosition,
    preservePositionOnToggle,
    startJump,
  };
}
