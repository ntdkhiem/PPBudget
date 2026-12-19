import { expect, it } from "vitest";
import { defaultForecast, forecastFromForm, retirementFromForm, savingsFromForm, suggestReport, suggestedMonth } from "./assistant-reports";

it("suggests a report without selecting data for unrelated chat", () => {
  expect(suggestReport("Hello there")).toBeUndefined();
  expect(suggestReport("What did I spend on subscriptions?")).toBe("subscriptions");
  expect(suggestReport("Where am I over budget?")).toBe("budget");
  expect(suggestReport("How do I optimize my budget?")).toBe("optimize");
  expect(suggestReport("Where could I cut back to save more each month?")).toBe("optimize");
  expect(suggestReport("How can I save $200 per month?")).toBe("optimize");
  expect(suggestReport("How can I fund my savings goal?")).toBe("optimize");
  expect(suggestReport("What if I cut spending by $200?")).toBe("forecast");
  expect(suggestReport("What's my net worth?")).toBe("net_worth");
  expect(suggestReport("What if I retire at 60?")).toBe("retirement");
  expect(suggestReport("Can I afford retirement?")).toBe("retirement");
  expect(suggestReport("How close am I to financial independence?")).toBe("retirement");
  expect(suggestReport("How about my savings goals?")).toBe("goals");
  expect(suggestReport("Show my cash flow")).toBe("cashflow");
  expect(suggestReport("My cash flow over the last six months")).toBe("cashflow");
  expect(suggestReport("My cash flow over the next six months")).toBe("forecast");
  expect(suggestReport("What if my subscription costs increase?")).toBe("forecast");
  expect(suggestReport("What did I spend last month?")).toBe("spending");
});

it("keeps saved retirement inputs unless explicitly changed, including zero and negative returns", () => {
  const form = new FormData();
  form.set("return", "");
  expect(retirementFromForm(form)).toEqual({});
  form.set("return", "0");
  expect(retirementFromForm(form)).toEqual({ return_bps: 0 });
  form.set("return", "-1.25");
  form.set("age", "62");
  form.set("extra", "100.29");
  form.set("spend", "54000");
  expect(retirementFromForm(form)).toEqual({
    return_bps: -125, age: 62, extra_monthly_cents: 10029, annual_spend_cents: 5400000,
  });
});

it("only sends the selected savings mode, with a whole-cent target and percentage cap", () => {
  const form = new FormData();
  form.set("limit", "20");
  form.set("amount", "123.45");
  form.set("goal", "chosen-goal");
  form.set("mode", "over");
  expect(savingsFromForm(form)).toEqual({ max_cut_percent: 20 });
  form.set("mode", "amount");
  expect(savingsFromForm(form)).toEqual({ max_cut_percent: 20, target_cents: 12345 });
  form.set("mode", "goal");
  expect(savingsFromForm(form)).toEqual({ max_cut_percent: 20, goal_id: "chosen-goal" });
});

it("suggests a forecast horizon and leaves dollar changes for explicit entry", () => {
  expect(defaultForecast("Can I afford $300?")).toEqual({ months: 6, scenarios: [] });
  expect(defaultForecast("a 3-month projection").months).toBe(3);
  expect(defaultForecast("next three months").months).toBe(3);
  expect(defaultForecast("next 12 months").months).toBe(12);
  expect(defaultForecast("twelve months").months).toBe(12);
});

it("preserves signed cents, zero starting cash and the remaining scenario after removal", () => {
  const form = new FormData();
  form.set("opening", "");
  form.set("spending1", "-100.29");
  form.set("when1", "1");
  expect(forecastFromForm(form, 3, [1])).toEqual({
    months: 3, opening_cents: undefined,
    scenarios: [{ income_delta_cents: 0, spending_delta_cents: -10029, purchase_cents: 0, purchase_month: 0 }],
  });
  form.set("opening", "0");
  form.set("income2", "10.50");
  form.set("purchase2", "599.99");
  form.set("when2", "3");
  const preview = forecastFromForm(form, 6, [1, 2]);
  expect(preview.opening_cents).toBe(0);
  expect(preview.scenarios[1]).toEqual({
    income_delta_cents: 1050, spending_delta_cents: 0, purchase_cents: 59999, purchase_month: 3,
  });
});

it("selects the requested month across year boundaries", () => {
  expect(suggestedMonth("last month", "2026-01")).toBe("2025-12");
  expect(suggestedMonth("this month vs last month", "2026-01")).toBe("2026-01");
  expect(suggestedMonth("in 2024-12", "2026-01")).toBe("2024-12");
});
