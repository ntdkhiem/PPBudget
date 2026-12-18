import { expect, it } from "vitest";
import { suggestReport, suggestedMonth } from "./assistant-reports";

it("suggests a report without selecting data for unrelated chat", () => {
  expect(suggestReport("Hello there")).toBeUndefined();
  expect(suggestReport("What did I spend on subscriptions?")).toBe("subscriptions");
  expect(suggestReport("Where am I over budget?")).toBe("budget");
  expect(suggestReport("What's my net worth?")).toBe("net_worth");
  expect(suggestReport("How about my savings goals?")).toBe("goals");
  expect(suggestReport("Show my cash flow")).toBe("cashflow");
  expect(suggestReport("What did I spend last month?")).toBe("spending");
});

it("selects the requested month across year boundaries", () => {
  expect(suggestedMonth("last month", "2026-01")).toBe("2025-12");
  expect(suggestedMonth("this month vs last month", "2026-01")).toBe("2026-01");
  expect(suggestedMonth("in 2024-12", "2026-01")).toBe("2024-12");
});
