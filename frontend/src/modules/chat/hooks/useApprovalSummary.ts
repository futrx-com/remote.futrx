import { approvalSummaryFields } from "@/modules/chat/services/approvalSummary.ts";

const approvalSummary = { approvalSummaryFields };

export function useApprovalSummary() {
  return approvalSummary;
}
