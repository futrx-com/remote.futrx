const LETTERS = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";

// The same kind of id the server makes, so something can be added without asking the server first.
export const newId = (): string => [...crypto.getRandomValues(new Uint8Array(26))].map((byte) => LETTERS[byte % LETTERS.length]).join("");
