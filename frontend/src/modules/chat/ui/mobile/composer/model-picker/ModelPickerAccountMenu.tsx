import { Pressable, Text, View } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";

/** Chips for choosing which signed-in account a provider's models run under. */
export function ModelPickerAccountMenu({
  accounts,
  selected,
  onSelect,
}: {
  accounts: { id: string; label: string }[];
  selected: string | undefined;
  onSelect: (id: string) => void;
}) {
  const t = useTheme();
  if (accounts.length < 2) return null;
  return (
    <View className="flex-row flex-wrap py-1">
      {accounts.map((account) => (
        <Pressable
          key={account.id}
          accessibilityRole="button"
          accessibilityState={{ selected: selected === account.id }}
          onPress={() => onSelect(account.id)}
          className="p-2 rounded-lg"
          style={{
            backgroundColor: selected === account.id ? t.tint : undefined,
          }}
        >
          <Text className="font-medium text-xs" style={{ color: t.text }}>
            {account.label}
          </Text>
        </Pressable>
      ))}
    </View>
  );
}
