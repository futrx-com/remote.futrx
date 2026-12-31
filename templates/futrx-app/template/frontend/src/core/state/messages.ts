// Short messages at the edge of the screen, and questions before something is deleted.
export interface Toast {
  id: number;
  text: string;
  tone: "plain" | "bad";
  action?: { label: string; run: () => void };
}

export interface Question {
  title: string;
  text?: string;
  action: string;
  danger?: boolean;
}

interface Messages {
  toasts: Toast[];
  question: (Question & { answer: (yes: boolean) => void }) | null;
}

let now: Messages = { toasts: [], question: null };
let last = 0;
const listeners = new Set<() => void>();
const show = (next: Partial<Messages>) => {
  now = { ...now, ...next };
  listeners.forEach((listener) => listener());
};

export const messages = () => now;

export function subscribeMessages(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function closeToast(id: number) {
  show({ toasts: now.toasts.filter((toast) => toast.id !== id) });
}

export function toast(text: string, { tone = "plain", action, stay = false }: { tone?: Toast["tone"]; action?: Toast["action"]; stay?: boolean } = {}) {
  last += 1;
  const id = last;
  show({ toasts: [...now.toasts.filter((item) => item.text !== text), { id, text, tone, ...(action ? { action } : {}) }].slice(-3) });
  if (!stay) {
    setTimeout(() => closeToast(id), action ? 8000 : 4000);
  }
}

// const yes = await ask({ title: "Delete this note?", action: "Delete", danger: true });
export function ask(question: Question): Promise<boolean> {
  now.question?.answer(false);
  return new Promise((resolve) => {
    show({
      question: {
        ...question,
        answer: (yes) => {
          show({ question: null });
          resolve(yes);
        }
      }
    });
  });
}
