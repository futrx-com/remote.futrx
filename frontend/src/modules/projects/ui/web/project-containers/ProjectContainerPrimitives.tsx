export function Loading({ text }: { text: string }) {
  return (
    <div className="rounded-md border border-line bg-tint px-3 py-4 text-center text-[12.5px] text-ink-300">
      {text}
    </div>
  );
}
