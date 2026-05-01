export type ChartTone = "success" | "danger" | "neutral";

export type ChartItem = {
  label: string;
  value: number;
  percent?: number;
  tone: ChartTone;
};
