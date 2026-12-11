import { expect, test } from "nsgo/test";

test("console logs at every level, an object as JSON", () => {
  console.log("log");
  console.info("info");
  console.debug("debug");
  console.warn("warn", { a: 1 });
  console.error("error", [1, 2]);
  expect(true).toBe(true);
});
