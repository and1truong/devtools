import { Line, LineChart, XAxis, YAxis } from "recharts";

import type { Month } from "../data";

export function Trend({ data }: { data: Month[] }) {
  return (
    <div data-probe="trend">
      <LineChart width={480} height={200} data={data}>
        <XAxis dataKey="month" />
        <YAxis />
        <Line dataKey="apples" stroke="#059669" isAnimationActive={false} />
      </LineChart>
    </div>
  );
}
