import { batch, colorScheme, effect, locale, platform, signal } from "nsgo";
import { Input } from "nsgo/base";
import { expect, open, test } from "nsgo/test";
import { Button } from "nsgo/ui";
import dot from "./assets/dot.png";
import { count, doubled, increment } from "./util";
import { Widget } from "./widget";

test("app modules importing nsgo signals load and keep reactive identity", () => {
  const before = count();
  const seen: number[] = [];
  effect(() => {
    seen.push(doubled());
  });
  expect(seen).toEqual([before * 2]);
  increment();
  expect(count()).toBe(before + 1);
  expect(doubled()).toBe((before + 1) * 2);
  expect(seen).toEqual([before * 2, (before + 1) * 2]);

  const a = signal(1);
  const b = signal(2);
  let runs = 0;
  effect(() => {
    a();
    b();
    runs++;
  });
  expect(runs).toBe(1);
  batch(() => {
    a.set(10);
    b.set(20);
  });
  expect(runs).toBe(2);
});

test("app modules importing JSX, nsgo/base and nsgo/ui build elements", () => {
  expect(typeof Input).toBe("function");
  expect(typeof Button).toBe("function");
  const node = <Widget label="Save" />;
  expect(node).toBeDefined();
});

test("nsgo environment and platform APIs work in a test file", () => {
  expect(locale()).toBe("en-US");
  expect(colorScheme()).toBe("light");
  expect(platform.os).toBe("ios");
  expect(platform.select({ ios: "apple", default: "other" })).toBe("apple");
});

test("imported image assets register and can be fetched by asset: URL", async () => {
  expect(dot.url).toBe("asset:/assets/dot.png");
  expect(dot.size).toEqual({ width: 2, height: 2 });
  const res = await fetch(dot.url);
  expect(res.status).toBe(200);
  expect(res.headers.get("content-type")).toBe("image/png");
  const bytes = new Uint8Array(await res.arrayBuffer());
  expect(bytes.slice(0, 4)).toEqual(new Uint8Array([0x89, 0x50, 0x4e, 0x47]));

  const missing = await fetch("asset:/missing.png").then(() => null, (e: Error) => e);
  expect(missing instanceof TypeError).toBe(true);
});

test("timers resolve inside an async test", async () => {
  const value = await new Promise<string>((resolve) => {
    setTimeout(() => resolve("ticked"), 5);
  });
  expect(value).toBe("ticked");
});

test("app module imports and open() work in the same test file", async () => {
  const app = await open("App.tsx");
  expect(app.shows("Pressed 0")).toBe(true);
  await app.press("id:count");
  expect(app.shows("Pressed 1")).toBe(true);
});
