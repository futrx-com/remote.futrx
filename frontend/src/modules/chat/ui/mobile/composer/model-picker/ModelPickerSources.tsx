import { Pressable, ScrollView, View } from "react-native";
import { Star } from "@/core/ui/mobile/icons";
import { ProviderIcon } from "@/core/ui/mobile/ProviderIcon";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";

/** The rail of providers, with Favorites first. */
export function ModelPickerSources({
  options,
  selected,
  onSelect,
}: {
  options: { value: string; label: string }[];
  selected: string;
  onSelect: (provider: string) => void;
}) {
  const t = useTheme();
  return (
    <ScrollView
      className="border-r max-w-[46px]"
      style={{ borderColor: t.line }}
      keyboardShouldPersistTaps="handled"
    >
      {[{ value: "", label: "Favorites" }, ...options].map((option) => (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={option.label}
          accessibilityState={{ selected: selected === option.value }}
          key={option.value}
          className="h-11 items-center justify-center"
          onPress={() => onSelect(option.value)}
        >
          {option.value ? (
            <ProviderIcon
              provider={option.value}
              className="h-5 w-5 text-ink-50"
            />
          ) : (
            <Star size={20} color={t.bright} />
          )}
          {selected === option.value && (
            <View
              className="absolute right-0 w-1 h-5 rounded-l"
              style={{ backgroundColor: t.link }}
            />
          )}
        </Pressable>
      ))}
    </ScrollView>
  );
}
