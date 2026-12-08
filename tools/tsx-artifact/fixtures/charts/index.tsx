// Fixture of TestTSXArtifacts (ccviewer/e2e): a component of several files that
// draws with recharts. All of its content is invented.
import { Leaf } from "lucide-react";

import { Bars, Trend } from "./components";
import { harvest, total } from "./data";

export default function HarvestCharts() {
  return (
    <main data-probe="title" className="p-4">
      <h1 className="flex items-center gap-2 text-xl font-bold">
        <Leaf /> Harvest
      </h1>
      <p data-probe="total">total {total(harvest)}</p>
      <Bars data={harvest} />
      <Trend data={harvest} />
    </main>
  );
}
