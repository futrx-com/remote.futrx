import { tableDataService } from "@/modules/chat/services/web/tableDataService.web.ts";

const tableData = { tableDataService };

export function useTableData() {
  return tableData;
}
