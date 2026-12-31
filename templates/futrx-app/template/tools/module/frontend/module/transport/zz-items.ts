import { send } from "#core/transport/request.ts";

export const ZZ_ITEMS = "/api/zz-items";

export interface ZzItem {
  id: string;
  title: string;
  details: string;
  createdAt: string;
  updatedAt: string;
}

export type Draft = Pick<ZzItem, "title" | "details">;

export const changeZzItem = (id: string, draft: Draft) => send<ZzItem>("PUT", `${ZZ_ITEMS}/${id}`, draft);
export const deleteZzItem = (id: string) => send("DELETE", `${ZZ_ITEMS}/${id}`);
