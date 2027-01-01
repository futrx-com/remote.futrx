/** How old the sidebar's knowledge of limit resets may get. The server asks the
 *  providers again at the same pace. */
export const LIMIT_RESET_CHECK_INTERVAL_MS = 60 * 60 * 1000;

/** How often an open app looks at whether that check is due. */
export const LIMIT_RESET_TICK_MS = 10 * 60 * 1000;
