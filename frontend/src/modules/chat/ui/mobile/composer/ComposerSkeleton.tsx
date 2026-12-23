import { View } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { Skeleton } from "@/core/ui/mobile/Skeleton";

export function ComposerSkeleton() {
  const theme = useTheme();
  return (
    <View className="mx-auto w-full max-w-[864px]">
      <View
        className="mx-3 mb-3 rounded-[22px] border px-3 pt-2.5 pb-2"
        style={{
          backgroundColor: theme.composer,
          borderColor: theme.composerEdge,
        }}
      >
        <View className="h-12 px-1.5 pt-3">
          <Skeleton className="h-2.5 w-44 max-w-[64%]" />
        </View>
        <View className="flex-row items-center gap-4 pt-1.5">
          <Skeleton className="size-6" />
          <Skeleton className="h-2.5 w-28 max-w-[38%]" />
          <Skeleton className="hidden md:flex h-2.5 w-16" />
          <Skeleton className="ml-auto size-9" />
        </View>
      </View>
    </View>
  );
}
