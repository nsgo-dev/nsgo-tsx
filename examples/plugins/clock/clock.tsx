import { Text, View } from "nsgo";
import type { Host } from "../api";

// An extension of the Plugins app: the app calls the default export with its API, and shows Panel among its own views.
export default async function activate(host: Host) {
  await host.commands.add({
    title: "Tell the time",
    run: () => `${host.app.name}'s clock says ${new Date().getFullYear()}`,
  });
}

export function Panel({ host }: { host: Host }) {
  return (
    <View class="p-3 rounded-xl bg-neutral-100 dark:bg-neutral-800">
      <Text testID="clock" class="text-sm text-neutral-900 dark:text-white">
        {`A clock for ${host.app.name}, API ${host.apiVersion}`}
      </Text>
    </View>
  );
}
