import { Text, View } from "nsgo";
import { Input } from "nsgo/base";
import { Button } from "nsgo/ui";

export function Widget(props: { label: string }) {
  return (
    <View>
      <Text>{props.label}</Text>
      <Input placeholder="type" />
      <Button>{props.label}</Button>
    </View>
  );
}
