import { Skeleton } from "@/core/ui/mobile/Skeleton.tsx";
import { Text, View } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";

// The preview sits outside the scroll container so it cannot change the
// restored reading position, even on a short screen.
export function MessageSkeleton() {
  const theme = useTheme();
  return (
    <View className="chat-opening-placeholder absolute inset-0 overflow-hidden px-4 pt-5 sm:px-6 md:px-8 md:pt-8">
      <View className="mx-auto w-full max-w-[48rem]">
        <View
          accessibilityRole="summary"
          className="mb-6 flex-row items-center"
          style={{ columnGap: 8 }}
        >
          <View
            className="size-1.5 rounded-full"
            style={{ backgroundColor: theme.muted }}
          />
          <Text
            className="font-sans text-sm leading-5"
            style={{ color: theme.muted }}
          >
            Loading conversation…
          </Text>
        </View>
        <View style={{ rowGap: 40 }}>
          <View style={{ rowGap: 24 }}>
            <Skeleton className="ms-auto h-10 w-[46%] !rounded-[1.25rem]" />
            <View style={{ rowGap: 14 }}>
              <Skeleton className="h-2.5 w-[94%]" />
              <Skeleton className="h-2.5 w-[80%]" />
              <Skeleton className="h-2.5 w-[53%]" />
            </View>
          </View>
          <View style={{ rowGap: 24, opacity: 0.6 }}>
            <Skeleton className="ms-auto h-10 w-[32%] !rounded-[1.25rem]" />
            <View style={{ rowGap: 14 }}>
              <Skeleton className="h-2.5 w-[88%]" />
              <Skeleton className="h-2.5 w-[63%]" />
            </View>
          </View>
        </View>
      </View>
    </View>
  );
}
