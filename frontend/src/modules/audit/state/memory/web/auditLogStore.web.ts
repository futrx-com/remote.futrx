import { createStore } from "zustand/vanilla";
import { EMPTY_AUDIT_FILTERS } from "@/modules/audit/constants/web/audit.web.ts";
import type { AuditLogState } from "@/modules/audit/models/web/audit.web.ts";
import type { AuditLogStateActions } from "@/modules/audit/models/web/auditPorts.web.ts";

export function createAuditLogStore() {
  return createStore<AuditLogState & AuditLogStateActions>()((set) => ({
    entries: [],
    filters: EMPTY_AUDIT_FILTERS,
    cursor: "",
    loading: false,
    loadingMore: false,
    error: null,
    setFilters: (filters) => set({ filters }),
    beginRefresh: () => set({ loading: true, error: null }),
    beginLoadMore: () => set({ loadingMore: true, error: null }),
    receiveEntries: (entries, cursor) => set({ entries, cursor }),
    failRequest: (error) => set({ error }),
    finishRefresh: () => set({ loading: false }),
    finishLoadMore: () => set({ loadingMore: false }),
  }));
}
