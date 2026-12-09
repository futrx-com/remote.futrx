/** The headline above a new thread's centred composer. */
export function ThreadEmptyState() {
  return (
    <div class="turn-enter mx-auto w-full max-w-[48rem] px-6 pb-6 text-center">
      <div class="hero-mark" aria-hidden="true">
        <img src="/brand-mark.png" alt="" />
      </div>
      <h2 class="text-balance text-[24px] font-semibold leading-tight tracking-[-0.035em] text-ink-50 sm:text-[28px]">
        What would you like to work on?
      </h2>
      <p class="mx-auto mt-2.5 max-w-lg text-[13px] leading-relaxed text-ink-400">
        Start with a goal, some notes, or a file you’d like help with.
      </p>
    </div>
  );
}
