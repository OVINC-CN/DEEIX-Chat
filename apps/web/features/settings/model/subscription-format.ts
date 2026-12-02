import { resolveModelOptionLabel } from "@/entities/model";
import {
  type BillingDisplayOptions,
  formatBillingDisplayAmountFromUSD,
  formatBillingDisplayBalanceFromUSD,
  formatBillingDisplayCompactAmountFromUSD,
  formatBillingDisplayPreciseAmountFromUSD,
  formatBillingDisplayUnitPriceFromUSD,
} from "@/entities/billing";

const DEFAULT_BILLING_DISPLAY: BillingDisplayOptions = { currency: "USD" };

export function formatAccountBalance(value: number, billingDisplay: BillingDisplayOptions = DEFAULT_BILLING_DISPLAY): string {
  return formatBillingDisplayBalanceFromUSD(value, billingDisplay);
}

export function formatUsageCost(value: number, billingDisplay: BillingDisplayOptions = DEFAULT_BILLING_DISPLAY): string {
  return formatBillingDisplayCompactAmountFromUSD(value, billingDisplay);
}

export function formatTooltipUsageCost(value: number, billingDisplay: BillingDisplayOptions = DEFAULT_BILLING_DISPLAY): string {
  return formatBillingDisplayPreciseAmountFromUSD(value, billingDisplay);
}

export function formatTooltipUnitPrice(value: number, billingDisplay: BillingDisplayOptions = DEFAULT_BILLING_DISPLAY): string {
  return formatBillingDisplayUnitPriceFromUSD(value, billingDisplay);
}

export function nanousdToUSD(value: number): number {
  if (!Number.isFinite(value) || value <= 0) return 0;
  return value / 1_000_000_000;
}

export function formatUsageSummaryCost(value: number, billingDisplay: BillingDisplayOptions = DEFAULT_BILLING_DISPLAY): string {
  if (!Number.isFinite(value) || value <= 0) {
    return formatBillingDisplayAmountFromUSD(0, billingDisplay, { maximumFractionDigits: 4 });
  }
  const compact = formatBillingDisplayCompactAmountFromUSD(value, billingDisplay, 0.0001);
  if (compact.startsWith("< ")) {
    return compact;
  }
  return formatBillingDisplayAmountFromUSD(value, billingDisplay, {
    minimumFractionDigits: 0,
    maximumFractionDigits: 4,
  });
}

export function formatUsageAxisTokens(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return "0";
  if (value >= 1_000_000) return `${(value / 1_000_000).toLocaleString("en-US", { maximumFractionDigits: 1 })}M`;
  if (value >= 1_000) return `${Math.round(value / 1_000).toLocaleString("en-US")}K`;
  return Math.round(value).toLocaleString("en-US");
}

export function formatLatency(value: number | null | undefined): string {
  if (!Number.isFinite(value ?? NaN) || (value ?? 0) <= 0) return "-";
  const ms = value ?? 0;
  if (ms < 1000) return `${Math.round(ms)}ms`;
  return `${(ms / 1000).toLocaleString("en-US", { maximumFractionDigits: 2 })}s`;
}

export function formatUsageTrendLatency(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return "0";
  return formatLatency(value);
}

export function formatTokenCount(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return "-";
  return value.toLocaleString("en-US");
}

export function formatFormulaTokenCount(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return "0";
  return value.toLocaleString("en-US");
}

export function formatDay(value: string | null | undefined): string {
  if (!value) return "-";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "-";
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${month}/${day}`;
}

export function formatMonthLabel(value: string | null | undefined, locale: string): string {
  if (!value) return "-";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "-";
  return new Intl.DateTimeFormat(locale, { month: "short" }).format(date);
}

export function formatFullMonthLabel(value: string | null | undefined, locale: string): string {
  if (!value) return "-";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "-";
  return new Intl.DateTimeFormat(locale, { year: "numeric", month: "long" }).format(date);
}

export function formatShortDate(value: string | null | undefined, locale: string): string {
  if (!value) return "-";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "-";
  return new Intl.DateTimeFormat(locale, {
    month: "2-digit",
    day: "2-digit",
  }).format(date);
}

export function formatMediumDate(value: string | null | undefined, locale: string): string {
  if (!value) return "-";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "-";
  return new Intl.DateTimeFormat(locale, {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(date);
}

export function formatUsageLogTime(value: string | null | undefined, locale: string): string {
  if (!value) return "-";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "-";
  return new Intl.DateTimeFormat(locale, {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  }).format(date);
}

export function modelDisplayLabel(model: { platformModelName?: string }): string {
  return resolveModelOptionLabel(model.platformModelName ?? "") || "-";
}
