import type { ZzItem } from "#modules/zz-items/transport/zz-items.ts";

const plain = (text: string) => text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();

// Every word has to be in it somewhere. Capitals and accents make no difference.
export function find(list: ZzItem[], words: string): ZzItem[] {
  const wanted = plain(words).split(/\s+/).filter(Boolean);
  return list.filter((zzItem) => {
    const text = plain(`${zzItem.title} ${zzItem.details}`);
    return wanted.every((word) => text.includes(word));
  });
}
