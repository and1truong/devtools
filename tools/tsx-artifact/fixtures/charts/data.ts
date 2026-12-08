export interface Month {
  month: string;
  apples: number;
  pears: number;
}

export const harvest: Month[] = [
  { month: "Jan", apples: 12, pears: 7 },
  { month: "Feb", apples: 18, pears: 9 },
  { month: "Mar", apples: 25, pears: 14 },
  { month: "Apr", apples: 31, pears: 22 },
];

export const total = (months: readonly Month[]): number => months.reduce((sum, m) => sum + m.apples + m.pears, 0);
