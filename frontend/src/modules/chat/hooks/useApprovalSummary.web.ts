import { approvalSummaryFields } from "@/modules/chat/services/approvalSummary.web.ts";

const approvalSummary = { approvalSummaryFields };

export function useApprovalSummary() {
  return approvalSummary;
}
