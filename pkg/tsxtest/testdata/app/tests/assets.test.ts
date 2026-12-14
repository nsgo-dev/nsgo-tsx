import { expect, open, test } from "nsgo/test";
import dot from "../assets/dot.png";
import { count, doubled, increment } from "../util";

test("a test file in a subdirectory imports app modules, assets and opens the app", async () => {
  const before = count();
  increment();
  expect(count()).toBe(before + 1);
  expect(doubled()).toBe((before + 1) * 2);

  expect(dot.url).toBe("asset:/assets/dot.png");
  const res = await fetch(dot.url);
  expect(res.status).toBe(200);

  const app = await open("../App.tsx");
  expect(app.shows("Pressed 0")).toBe(true);
});
