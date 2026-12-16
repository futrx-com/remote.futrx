import type { foldText } from "@/core/services/web/textFoldService.web.ts";
import type { RegisteredSkill } from "@/modules/chat/models/web/skill.web.ts";
import { skillSearchService } from "@/modules/chat/services/web/skillSearchService.web.ts";

type CommandPaletteKeyAction =
  "dismiss" | "next" | "previous" | "choose" | "ignore";

class CommandPaletteState {
  // Only a standalone slash token is eligible. A second slash identifies
  // a path, and the caret must be at the end of the token.
  query(text: string, caret = text.length): string | null {
    if (caret < text.length && !/[\s,;!?)]/u.test(text[caret])) return null;
    const token = /(?:^|\s)\/([\p{L}\p{M}\p{N}_:-]*)$/u.exec(
      text.slice(0, caret),
    );
    return token?.[1] ?? null;
  }

  insert(text: string, caret: number, skill: RegisteredSkill) {
    const query = this.query(text, caret);
    if (query === null) return null;
    const name = (skill.command || skill.name).replace(/^[/$]+/, "");
    const before = text.slice(0, caret - query.length - 1);
    const after = text.slice(caret);
    const prefix = before + "/" + name;
    return {
      text: prefix + (after || " "),
      caret: prefix.length + (!after || after.startsWith(" ") ? 1 : 0),
    };
  }

  filter(
    skills: RegisteredSkill[],
    query: string | null,
    fold?: typeof foldText,
  ): RegisteredSkill[] {
    return skillSearchService.filter(skills, query, fold);
  }

  actionForKey(key: string, itemCount: number): CommandPaletteKeyAction {
    if (key === "Escape") return "dismiss";
    if (itemCount === 0) return "ignore";

    switch (key) {
      case "ArrowDown":
        return "next";
      case "ArrowUp":
        return "previous";
      case "Enter":
      case "Tab":
        return "choose";
      default:
        return "ignore";
    }
  }

  moveHighlight(highlight: number, step: -1 | 1, itemCount: number): number {
    return itemCount ? (highlight + step + itemCount) % itemCount : 0;
  }

  selectedItem(
    items: RegisteredSkill[],
    highlight: number,
  ): RegisteredSkill | undefined {
    return items[Math.min(highlight, items.length - 1)];
  }
}

export const commandPaletteState = new CommandPaletteState();
