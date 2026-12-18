import { Loader } from "@/core/ui/web/icons.web.tsx";

export function LoadingScreen() {
  return (
    <div className="app-shell grid place-items-center bg-app text-ink-300">
      <div className="grid place-items-center gap-3">
        <Loader className="w-6 h-6 animate-spin" />
        <span className="text-sm">Loading</span>
      </div>
    </div>
  );
}
