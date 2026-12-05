// The app's TSX tests, each on a device of its own whose Storage open's storage fills: nsgo test runs them headless, or on a platform with -target.
import { expect, open, test } from "nsgo/test";

test("adds a note, edits it and keeps it on the device", async () => {
  const app = await open("App.tsx");
  await app.waitFor("id:empty");

  await app.press("id:new");
  await app.waitFor("id:text");
  await app.type("id:text", "Groceries");
  await app.back();
  await app.waitFor("id:editor", { state: "gone" });
  expect(app.texts()).toContain("Groceries");
  expect(app.shows("id:empty")).toBe(false);

  await app.press("id:note-1");
  await app.waitFor("id:text");
  expect(app.value("id:text")).toBe("Groceries");
  await app.clear("id:text");
  await app.type("id:text", "Shopping");
  await app.back();
  await app.waitFor("id:editor", { state: "gone" });
  expect(app.texts()).toContain("Shopping");
  expect(app.texts()).not.toContain("Groceries");
  await app.waitUntil(() => app.storage().notes === JSON.stringify([{ id: 1, text: "Shopping" }]));
});

test("drops a note left empty", async () => {
  const app = await open("App.tsx");
  await app.waitFor("id:empty");

  await app.press("id:new");
  await app.waitFor("id:text");
  await app.back();
  await app.waitFor("id:editor", { state: "gone" });
  await app.waitFor("id:empty");
  await app.waitUntil(() => app.storage().notes === "[]");
});

test("lists the notes on the device and deletes one", async () => {
  const saved = [
    { id: 2, text: "Trip\nPack the charger" },
    { id: 1, text: "Ideas" },
  ];
  const app = await open("App.tsx", { storage: { notes: JSON.stringify(saved) } });
  await app.waitFor("id:note-2");
  expect(app.texts()).toContain("Trip");
  expect(app.texts()).toContain("Pack the charger");

  await app.press("id:note-2");
  await app.waitFor("id:text");
  expect(app.value("id:text")).toBe("Trip\nPack the charger");
  await app.press("id:delete");
  await app.waitFor("id:editor", { state: "gone" });
  expect(app.shows("id:note-2")).toBe(false);
  expect(app.texts()).toContain("Ideas");
  await app.waitUntil(() => app.storage().notes === JSON.stringify([{ id: 1, text: "Ideas" }]));
});

test("shows notes it cannot read and leaves them on the device", async () => {
  const app = await open("App.tsx", { storage: { notes: "{" } });
  await app.waitFor("id:problem");
  expect(app.shows("id:empty")).toBe(false);
  expect(app.storage().notes).toBe("{");
});
