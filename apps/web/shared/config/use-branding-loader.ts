"use client";

import * as React from "react";

import { getPublicBranding, type BrandingDTO } from "@/shared/api/branding";
import { DEFAULT_BRANDING, setBrandingSnapshot } from "@/shared/config/branding";

const BRANDING_FALLBACK_DELAY_MS = 3_000;
const BRANDING_RETRY_DELAY_MS = 1_000;

let brandingRequest: Promise<BrandingDTO> | null = null;

function requestBranding(): Promise<BrandingDTO> {
  brandingRequest ??= getPublicBranding().catch((error) => {
    brandingRequest = null;
    throw error;
  });
  return brandingRequest;
}

/** Loads public branding with a bounded fallback delay and one retry. */
export function useBrandingLoader(): { branding: BrandingDTO; ready: boolean } {
  const [branding, setBranding] = React.useState(DEFAULT_BRANDING);
  const [ready, setReady] = React.useState(false);

  React.useLayoutEffect(() => {
    let active = true;
    const fallbackTimer = window.setTimeout(() => {
      if (active) {
        setReady(true);
      }
    }, BRANDING_FALLBACK_DELAY_MS);
    let retryTimer: number | undefined;
    const applyBranding = (nextBranding: BrandingDTO) => {
      if (!active) {
        return;
      }
      setBrandingSnapshot(nextBranding);
      window.clearTimeout(fallbackTimer);
      setBranding(nextBranding);
      setReady(true);
    };
    const handleLoadFailure = () => {
      if (!active) {
        return;
      }
      window.clearTimeout(fallbackTimer);
      setReady(true);
      window.clearTimeout(retryTimer);
      retryTimer = window.setTimeout(() => {
        void requestBranding().then(applyBranding).catch((): undefined => undefined);
      }, BRANDING_RETRY_DELAY_MS);
    };

    void requestBranding().then(applyBranding).catch(handleLoadFailure);

    return () => {
      active = false;
      window.clearTimeout(fallbackTimer);
      window.clearTimeout(retryTimer);
    };
  }, []);

  return { branding, ready };
}
