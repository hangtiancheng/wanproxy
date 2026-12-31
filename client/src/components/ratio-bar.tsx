import { formatBytes } from "@/lib/format";

export function RatioBar({
  appBytes,
  wireBytes,
}: {
  appBytes: number;
  wireBytes: number;
}) {
  const pct = appBytes > 0 ? Math.min(100, (wireBytes / appBytes) * 100) : 0;
  return (
    <div className="flex flex-col gap-1">
      <div className="relative h-2.5 w-full overflow-hidden rounded-full bg-muted">
        <div
          className="absolute inset-y-0 left-0 rounded-full bg-linear-to-r from-chart-1 to-chart-2 transition-all duration-300"
          style={{ width: `${Math.max(pct, pct > 0 ? 1.5 : 0)}%` }}
        />
      </div>
      <div className="flex justify-between font-mono text-[11px] text-muted-foreground">
        <span>
          wire{" "}
          <b className="font-medium text-chart-1">{formatBytes(wireBytes)}</b>
        </span>
        <span>app layer {formatBytes(appBytes)}</span>
      </div>
    </div>
  );
}
