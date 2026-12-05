// A labelled one-line text field, as on the sign-in forms.
import { Text, View } from "nsh";
import { Input } from "nsh/base";

export function Field(props: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  masked?: boolean;
  onSubmit?: () => void;
}) {
  return (
    <View class="gap-1">
      <Text class="text-xs font-semibold text-muted-foreground">{props.label}</Text>
      <Input
        value={props.value}
        onChange={({ value }) => props.onChange(value)}
        onSubmit={() => props.onSubmit?.()}
        placeholder={props.placeholder}
        masked={props.masked}
        autoCorrect={false}
        autoCapitalize="none"
        accessibilityLabel={props.label}
        class="h-8 rounded-(--radius) border border-input bg-card px-2.5 text-[13.5px] text-foreground placeholder:text-faint focus:border-ring"
      />
    </View>
  );
}
