import { computed, signal } from "nsgo";

export const count = signal(0);
export const doubled = computed(() => count() * 2);

export function increment() {
  count.update((n) => n + 1);
}
