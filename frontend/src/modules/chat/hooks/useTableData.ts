import { tableDataService } from "@/modules/chat/services/tableDataService.ts";

const tableData = { tableDataService };

export function useTableData() {
  return tableData;
}
