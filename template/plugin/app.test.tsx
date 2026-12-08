// The plugin's TSX tests: nsgo test runs them headless, or on a platform
// with -target.
import { expect, open, test } from "nsgo/test";

test("greets through the host and counts waves", async () => {
  const app = await open("App.tsx", {
    host: { handlers: { greet: () => "Hello from host" } },
  });
  await app.waitFor("text:Hello from host");
  expect(app.value("id:greeting")).toBe("Hello from host");
  expect(app.value("id:waves")).toBe("Waved 0 times");
  await app.press("role:button[Wave]");
  expect(app.value("id:waves")).toBe("Waved 1 time");
});

test("restores saved waves from storage", async () => {
  const app = await open("App.tsx", {
    storage: { waves: "2" },
    host: { handlers: { greet: () => "Welcome back" } },
  });
  await app.waitFor("text:Waved 2 times");
  expect(app.value("id:waves")).toBe("Waved 2 times");
});
