import assert from "node:assert/strict";
import test from "node:test";
import {
  formatBillingDisplayBalanceFromUSD,
  formatBillingDisplayCompactAmountFromUSD,
  formatBillingDisplayUnitPriceFromUSD,
} from "../entities/billing/lib/billing-display.ts";

test("switching the billing currency preserves prices, signed balances and small charges", () => {
  for (const [currency, symbol] of [["USD", "$"], ["CNY", "¥"]]) {
    const display = { currency };
    assert.equal(formatBillingDisplayUnitPriceFromUSD(10, display), `${symbol}10.00`);
    assert.equal(formatBillingDisplayBalanceFromUSD(-10, display), `-${symbol}10.000000`);
    assert.equal(formatBillingDisplayCompactAmountFromUSD(0.000002, display), `${symbol}0.000002`);
  }
});
