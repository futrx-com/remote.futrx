import { tableDataService } from "@/modules/chat/services/tableDataService.web.ts";

const tableData = { tableDataService };

export function useTableData() {
  return tableData;
}
