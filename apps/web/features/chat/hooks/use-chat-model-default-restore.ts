"use client";

import * as React from "react";

import type { ConversationOptions } from "@/shared/api/conversation-types";

export function useChatModelDefaultRestore({
  open,
  loadDefaults,
  onRestore,
  onError,
}: {
  open: boolean;
  loadDefaults: () => Promise<ConversationOptions | null>;
  onRestore: (options: ConversationOptions) => void;
  onError: (reason: "unavailable" | "failed") => void;
}) {
  const requestRef = React.useRef<AbortController | null>(null);
  const [pending, setPending] = React.useState(false);

  const cancel = React.useCallback(() => {
    requestRef.current?.abort();
    requestRef.current = null;
    setPending(false);
  }, []);

  React.useLayoutEffect(() => {
    if (!open) cancel();
    return () => requestRef.current?.abort();
  }, [cancel, open]);

  const restore = React.useCallback(async () => {
    if (!open || requestRef.current) return;
    const request = new AbortController();
    requestRef.current = request;
    setPending(true);
    try {
      const defaults = await loadDefaults();
      if (request.signal.aborted) return;
      if (defaults) onRestore(defaults);
      else onError("unavailable");
    } catch {
      if (!request.signal.aborted) onError("failed");
    } finally {
      if (!request.signal.aborted) {
        requestRef.current = null;
        setPending(false);
      }
    }
  }, [loadDefaults, onError, onRestore, open]);

  return { pending, restore, cancel };
}
