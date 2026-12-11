// `expect` tells undefined, null and a value apart (NSH's Expect test):
// one case per matcher, the failure's message checked too.
import { expect, test } from "nsgo/test";

/** What f throws, its message; fails when it throws nothing. */
function thrown(f: () => void): string {
  try {
    f();
  } catch (e) {
    return (e as Error).message;
  }
  throw new Error(`${f} threw nothing`);
}

test("toBeNull, toBeUndefined and toBeDefined tell null, undefined and a value apart", () => {
  expect(null).toBeNull();
  expect(undefined).not.toBeNull();
  expect(undefined).toBeUndefined();
  expect(null).not.toBeUndefined();
  expect(null).toBeDefined();
  expect(undefined).not.toBeDefined();
  expect(0).toBeDefined();
  expect(thrown(() => expect(undefined).toBeNull())).toBe("expected undefined to be null");
  expect(thrown(() => expect(null).toBeUndefined())).toBe("expected null to be undefined");
  expect(thrown(() => expect(null).not.toBeDefined())).toBe("expected null not to be defined");
});
