import { expect, test } from "nsgo/test";
import { exportTasks, FocusLog } from "app/native";
import { addTask, clearCompleted, completed, filter, remaining, tasks, toggleTask, visible } from "./tasks";

test("app modules with signals and computed state work directly in tests", () => {
  const initialRemaining = remaining();
  const initialCompleted = completed();

  expect(addTask("   ", "low")).toBe(false);
  expect(addTask("Write unit tests", "high")).toBe(true);
  expect(remaining()).toBe(initialRemaining + 1);

  const added = tasks()[tasks().length - 1];
  expect(added.title).toBe("Write unit tests");
  toggleTask(added.id);
  expect(completed()).toBe(initialCompleted + 1);

  filter.set("done");
  expect(visible().some((t) => t.id === added.id)).toBe(true);

  clearCompleted();
  expect(completed()).toBe(0);
  filter.set("all");
});

test("registered Go classes and async functions work in tests", async () => {
  const log = new FocusLog();
  log.record(120);
  expect(log.summary).toBe("1 session · 2 min");

  const steps: number[] = [];
  const md = await exportTasks(["First", "Second"], [false, true], (n: number) => steps.push(n));
  expect(md).toBe("- [ ] First\n- [x] Second\n");
  expect(steps).toEqual([1, 2]);
});
