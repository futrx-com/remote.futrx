import { useCallback, useEffect, useState } from "preact/hooks";
import { useStore } from "zustand";
import { createAuditLog } from "@/modules/audit/state/memory/web/audit.web.ts";
import type {
  AuditEntry,
  AuditFilters,
} from "@/modules/audit/models/web/audit.web.ts";

export interface AuditLog {
  entries: AuditEntry[];
  filters: AuditFilters;
  loading: boolean;
  loadingMore: boolean;
  hasMore: boolean;
  error: string | null;
  exportUrl: string;
  setFilters: (filters: AuditFilters) => void;
  refresh: () => Promise<void>;
  loadMore: () => Promise<void>;
}

export function useAuditLog(enabled: boolean): AuditLog {
  const [{ store, commands, exportUrl }] = useState(createAuditLog);
  const entries = useStore(store, (state) => state.entries);
  const filters = useStore(store, (state) => state.filters);
  const cursor = useStore(store, (state) => state.cursor);
  const loading = useStore(store, (state) => state.loading);
  const loadingMore = useStore(store, (state) => state.loadingMore);
  const error = useStore(store, (state) => state.error);
  const setFilters = useStore(store, (state) => state.setFilters);

  const refresh = useCallback(
    () => commands.refresh(filters),
    [commands, filters],
  );
  const loadMore = useCallback(
    () => commands.loadMore(filters, cursor, loadingMore),
    [commands, cursor, filters, loadingMore],
  );

  // Filter changes and enabling the view start a request from the same effect
  // as before; changing filters alone does not invalidate a pending response.
  useEffect(() => {
    if (enabled) void refresh();
  }, [enabled, refresh]);

  return {
    entries,
    filters,
    loading,
    loadingMore,
    error,
    hasMore: Boolean(cursor),
    exportUrl: exportUrl(filters),
    setFilters,
    refresh,
    loadMore,
  };
}
