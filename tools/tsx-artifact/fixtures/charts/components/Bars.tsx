import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";

import type { Month } from "../data";

// A fixed size and no animation: what is drawn is there at once.
export default function Bars({ data }: { data: Month[] }) {
  return (
    <div data-probe="bars">
      <BarChart width={480} height={240} data={data}>
        <CartesianGrid strokeDasharray="3 3" />
        <XAxis dataKey="month" />
        <YAxis />
        <Bar dataKey="apples" fill="#059669" isAnimationActive={false} />
        <Bar dataKey="pears" fill="#d97706" isAnimationActive={false} />
      </BarChart>
    </div>
  );
}
