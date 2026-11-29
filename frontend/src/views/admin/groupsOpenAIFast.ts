import type { DailyTimeRange } from "@/types";

export function cloneFreeOpenAIFastTimeRanges(
  ranges?: DailyTimeRange[] | null,
): DailyTimeRange[] {
  return (ranges ?? []).map((range) => ({ ...range }));
}

export function isValidFreeOpenAIFastTimeRange(range: DailyTimeRange): boolean {
  const clock = /^([01]\d|2[0-3]):[0-5]\d$/;
  return clock.test(range.start) && clock.test(range.end) && range.start !== range.end;
}

export function supportsGroupOpenAIFast(platform: string): boolean {
  return platform === "openai" || platform === "composite";
}

export function normalizeGroupOpenAIFast(
  platform: string,
  enabled: boolean,
): boolean {
  return supportsGroupOpenAIFast(platform) && enabled;
}
