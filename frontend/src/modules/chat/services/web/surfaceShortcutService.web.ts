import type { SurfaceOption } from "@/modules/chat/models/web/surface.web.ts";

// One letter per surface: its first free letter, so built-in and installed
// surfaces never answer to the same key.
class SurfaceShortcutService {
  assign(surfaces: SurfaceOption[]): Map<string, string> {
    const keys = new Map<string, string>();
    const taken = new Set<string>();
    for (const surface of surfaces) {
      const letter = Array.from(surface.label.toUpperCase()).find(
        (character) => /[A-Z]/.test(character) && !taken.has(character),
      );
      if (!letter) continue;
      taken.add(letter);
      keys.set(surface.id, letter);
    }
    return keys;
  }
}

export const surfaceShortcutService = new SurfaceShortcutService();
