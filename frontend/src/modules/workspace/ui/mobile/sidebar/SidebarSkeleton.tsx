import { Div } from "@/core/ui/mobile/Dom";
import { Skeleton } from "@/core/ui/mobile/Skeleton";

// Fixed widths, not random ones: a placeholder that reshuffles between renders
// reads as content changing rather than content arriving.
const PLACEHOLDER_GROUPS = [
  {
    header: "w-[42%]",
    chats: ["w-[70%]", "w-[54%]", "w-[63%]", "w-[46%]", "w-[58%]"],
  },
  { header: "w-[30%]", chats: ["w-[61%]", "w-[74%]", "w-[49%]", "w-[66%]"] },
  { header: "w-[48%]", chats: ["w-[57%]", "w-[68%]", "w-[44%]"] },
];

const AGE_WIDTHS = ["w-5", "w-6", "w-4"];

export function SidebarSkeleton() {
  return (
    <Div
      accessibilityRole="progressbar"
      accessibilityLabel="Loading projects"
      className="gap-2.5 pt-1"
    >
      {PLACEHOLDER_GROUPS.map((group, groupIndex) => (
        <Div key={groupIndex}>
          <Div className="flex items-center gap-1.5 py-1.5 pl-1 pr-1">
            <Skeleton className="h-3.5 w-3.5 flex-none rounded" />
            <Skeleton className={`h-2 ${group.header}`} />
          </Div>
          <Div className="mt-1.5 pl-3 pr-0.5">
            {group.chats.map((width, chatIndex) => (
              <Div
                key={chatIndex}
                className="flex h-8 items-center gap-2 rounded-control pl-2 pr-2.5"
              >
                <Skeleton className={`h-2.5 ${width}`} />
                <Div className="flex-1" />
                <Skeleton
                  className={`h-2 flex-none ${AGE_WIDTHS[chatIndex % AGE_WIDTHS.length]}`}
                />
              </Div>
            ))}
          </Div>
        </Div>
      ))}
    </Div>
  );
}
