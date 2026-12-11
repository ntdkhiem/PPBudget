import { expect, it } from "vitest";
import { activeNavHref } from "./active-nav";

const items = ["/", "/settings", "/settings/categories", "/settings/rules", "/settings/importer", "/wealth"]
  .map(href => ({ href }));

it.each([
  ["/settings/categories", "/settings/categories"],
  ["/settings/categories/detail", "/settings/categories"],
  ["/settings/rules", "/settings/rules"],
  ["/settings/importer", "/settings/importer"],
  ["/settings", "/settings"],
  ["/wealth/cash", "/wealth"],
  ["/", "/"],
  ["/settings-other", undefined],
])("selects the sidebar link for %s", (path, expected) => {
  expect(activeNavHref(path!, items)).toBe(expected);
});
