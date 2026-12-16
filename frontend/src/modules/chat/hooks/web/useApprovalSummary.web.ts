import { approvalSummaryFields } from "@/modules/chat/services/web/approvalSummary.web.ts";

const approvalSummary = { approvalSummaryFields };

export function useApprovalSummary() {
  return approvalSummary;
}
