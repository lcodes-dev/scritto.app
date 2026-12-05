// A sender's initials on a color picked from their name, the same color every
// time, or the logo a verified sender's domain publishes.
import { Image, Text, View } from "nsh";

const AVATAR_COLORS = ["#D9480F", "#0C8599", "#7048E8", "#C2255C", "#1C7ED6", "#5C940D", "#E67700", "#2B8A3E"];

export function Avatar(props: { name: string; size?: number; logo?: string | null }) {
  const size = () => props.size ?? 28;
  const initials = () =>
    props.name
      .split(" ")
      .filter((word) => word.length > 0)
      .slice(0, 2)
      .map((word) => word[0].toUpperCase())
      .join("");
  const color = () => {
    let sum = 0;
    for (const character of props.name) sum += character.codePointAt(0) ?? 0;
    return AVATAR_COLORS[sum % AVATAR_COLORS.length];
  };
  return (
    <If when={!props.logo} else={<Image src={props.logo!} accessibilityElementsHidden class="rounded-full" style={{ width: size(), height: size() }} />}>
    <View
      accessibilityElementsHidden
      class="items-center justify-center rounded-full"
      style={{ width: size(), height: size(), backgroundColor: color() }}
    >
      <Text class="font-semibold text-white" style={{ fontSize: size() * 0.4 }}>
        {initials()}
      </Text>
    </View>
    </If>
  );
}
