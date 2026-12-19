import { useMemo } from "react";
import Svg, { Rect } from "react-native-svg";
import { useQrGenerator } from "@/core/hooks/useQrGenerator.ts";
import { Div } from "@/core/ui/mobile/Dom";

export function QrCode({
  value,
  size = 200,
  className,
}: {
  value: string;
  size?: number;
  className?: string;
}) {
  const qrGenerator = useQrGenerator();
  // A failed render leaves the code blank; the enrollment UI always shows the
  // secret as a manual-entry fallback.
  const modules = useMemo(() => {
    try {
      const code = qrGenerator.createMatrix(value);
      const dark: { x: number; y: number }[] = [];
      for (let y = 0; y < code.size; y++)
        for (let x = 0; x < code.size; x++)
          if (code.isDark(x, y)) dark.push({ x, y });
      return { size: code.size, dark };
    } catch {
      return null;
    }
  }, [qrGenerator, value]);

  return (
    <Div
      className={className}
      accessibilityLabel="Two-factor authentication QR code"
    >
      <Svg
        width={size}
        height={size}
        viewBox={`-1 -1 ${(modules?.size ?? 0) + 2} ${(modules?.size ?? 0) + 2}`}
      >
        <Rect
          x={-1}
          y={-1}
          width={(modules?.size ?? 0) + 2}
          height={(modules?.size ?? 0) + 2}
          fill="#fff"
        />
        {modules?.dark.map(({ x, y }) => (
          <Rect
            key={`${x}-${y}`}
            x={x}
            y={y}
            width={1.02}
            height={1.02}
            fill="#000"
          />
        ))}
      </Svg>
    </Div>
  );
}
