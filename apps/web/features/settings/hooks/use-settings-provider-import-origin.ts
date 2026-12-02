"use client";

import * as React from "react";


const noopSubscribe = () => () => {};
const readOrigin = () => window.location.origin;

/** Origin that import links point at; empty while prerendering. */
export function useSettingsProviderImportOrigin(): string {
  return React.useSyncExternalStore(noopSubscribe, readOrigin, () => "");
}
