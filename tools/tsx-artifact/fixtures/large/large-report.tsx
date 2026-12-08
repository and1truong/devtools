// @title Large synthetic report
// Fixture of TestTSXArtifacts (ccviewer/e2e): a large single component with types,
// hooks, icons and Tailwind classes. All of its content is invented.
import React, { useMemo, useState, type ReactNode } from "react";
import { Activity, Boxes, Camera, Leaf } from "lucide-react";

type Trend = "up" | "down" | "flat";

interface Row {
  id: number;
  name: string;
  value: number;
  trend: Trend;
}

const trends: readonly Trend[] = ["up", "down", "flat"];

function rows<T extends string>(prefix: T, count: number): Row[] {
  return Array.from({ length: count }, (_, i) => ({
    id: i + 1,
    name: `${prefix} ${i + 1}`,
    value: ((i * 37) % 101) + 1,
    trend: trends[i % trends.length]!,
  }));
}

const Card = ({ title, children }: { title: string; children?: ReactNode }) => (
  <section data-probe="card" className="rounded-lg border p-4 shadow-sm">
    <h2 className="text-lg font-semibold">{title}</h2>
    {children}
  </section>
);

function Section1({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Harbor", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 1">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section2({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Meadow", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 2">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section3({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Orchard", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 3">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section4({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Quarry", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 4">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section5({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Summit", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 5">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section6({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Garden", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 6">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section7({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Harbor", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 7">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section8({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Meadow", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 8">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section9({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Orchard", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 9">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section10({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Quarry", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 10">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section11({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Summit", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 11">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section12({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Garden", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 12">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section13({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Harbor", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 13">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section14({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Meadow", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 14">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section15({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Orchard", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 15">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section16({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Quarry", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 16">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section17({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Summit", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 17">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section18({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Garden", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 18">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section19({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Harbor", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 19">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section20({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Meadow", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 20">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section21({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Orchard", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 21">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section22({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Quarry", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 22">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section23({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Summit", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 23">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section24({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Garden", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 24">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section25({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Harbor", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 25">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section26({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Meadow", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 26">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section27({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Orchard", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 27">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section28({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Quarry", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 28">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section29({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Summit", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 29">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section30({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Garden", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 30">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section31({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Harbor", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 31">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section32({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Meadow", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 32">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section33({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Orchard", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 33">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section34({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Quarry", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 34">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section35({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Summit", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 35">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section36({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Garden", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 36">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section37({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Harbor", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 37">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section38({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Meadow", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 38">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section39({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Orchard", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 39">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section40({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Quarry", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 40">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section41({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Summit", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 41">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section42({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Garden", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 42">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section43({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Harbor", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 43">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section44({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Meadow", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 44">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section45({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Orchard", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 45">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section46({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Quarry", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 46">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section47({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Summit", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 47">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section48({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Garden", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 48">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section49({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Harbor", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 49">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section50({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Meadow", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 50">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section51({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Orchard", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 51">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section52({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Quarry", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 52">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section53({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Summit", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 53">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section54({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Garden", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 54">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section55({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Harbor", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 55">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section56({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Meadow", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 56">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-sky-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-sky-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section57({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Orchard", 4), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 57">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Boxes size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-amber-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-amber-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section58({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Quarry", 5), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 58">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Camera size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-rose-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-rose-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section59({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Summit", 6), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 59">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Leaf size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-violet-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-violet-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Section60({ filter }: { filter: Trend | null }) {
  const data = useMemo(() => rows("Garden", 3), []);
  const shown = data.filter((row) => filter === null || row.trend === filter);
  const total = shown.reduce<number>((sum, row) => sum + row.value, 0);
  return (
    <Card title="Section 60">
      <p className="flex items-center gap-2 text-sm text-gray-500">
        <Activity size={14} /> total {total.toLocaleString("en-US")}
      </p>
      <ul className="mt-2 divide-y">
        {shown.map((row) => (
          <li key={row.id} className="flex justify-between py-1 hover:bg-emerald-500/10">
            <span>{row.name}</span>
            <span className="tabular-nums text-emerald-700">{row.value}</span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

const sections = [
  Section1, Section2, Section3, Section4, Section5, Section6,
  Section7, Section8, Section9, Section10, Section11, Section12,
  Section13, Section14, Section15, Section16, Section17, Section18,
  Section19, Section20, Section21, Section22, Section23, Section24,
  Section25, Section26, Section27, Section28, Section29, Section30,
  Section31, Section32, Section33, Section34, Section35, Section36,
  Section37, Section38, Section39, Section40, Section41, Section42,
  Section43, Section44, Section45, Section46, Section47, Section48,
  Section49, Section50, Section51, Section52, Section53, Section54,
  Section55, Section56, Section57, Section58, Section59, Section60,
];

export default function LargeReport() {
  const [filter, setFilter] = useState<Trend | null>(null);
  return (
    <main data-probe="title" className="p-4 font-bold">
      <h1 className="text-2xl">Large synthetic report</h1>
      <div data-probe="swatch" className="h-[7px] w-[13px] bg-red-500/70" />
      <button data-probe="button" type="button" className="rounded border px-3 py-1" onClick={() => setFilter("up")}>
        Only rising
      </button>
      <p data-probe="filter">filter: {filter ?? "none"}</p>
      <div className="mt-4 grid grid-cols-3 gap-4 font-normal">
        {sections.map((Section, i) => (
          <React.Fragment key={i}>
            <Section filter={filter} />
          </React.Fragment>
        ))}
      </div>
    </main>
  );
}
