import { describe, expect, it } from "vitest";

import {
  normalizeGroupOpenAIFast,
  cloneFreeOpenAIFastTimeRanges,
  isValidFreeOpenAIFastTimeRange,
  supportsGroupOpenAIFast,
} from "../groupsOpenAIFast";
import en from "@/i18n/locales/en/admin/overview";
import zh from "@/i18n/locales/zh/admin/overview";

describe("groupsOpenAIFast", () => {
  it("keeps omitted windows all-day and clones stored windows for editing", () => {
    expect(cloneFreeOpenAIFastTimeRanges()).toEqual([]);
    expect(cloneFreeOpenAIFastTimeRanges(null)).toEqual([]);
    const source = [{ start: "22:00", end: "02:00" }];
    const edit = cloneFreeOpenAIFastTimeRanges(source);
    edit[0].start = "23:00";
    expect(source[0].start).toBe("22:00");
  });

  it.each([
    ["09:00", "11:00", true], ["22:00", "02:00", true],
    ["", "", false], ["09:00", "", false], ["09:00", "09:00", false],
    ["9:00", "11:00", false], ["24:00", "11:00", false], ["09:60", "11:00", false],
  ])("validates daily time range %s–%s", (start, end, valid) => {
    expect(isValidFreeOpenAIFastTimeRange({ start, end })).toBe(valid);
  });

  it("supports OpenAI and composite groups", () => {
    expect(supportsGroupOpenAIFast("openai")).toBe(true);
    expect(supportsGroupOpenAIFast("composite")).toBe(true);
    expect(supportsGroupOpenAIFast("anthropic")).toBe(false);
  });

  it("clears stale enabled state on unsupported platforms", () => {
    expect(normalizeGroupOpenAIFast("openai", true)).toBe(true);
    expect(normalizeGroupOpenAIFast("composite", true)).toBe(true);
    expect(normalizeGroupOpenAIFast("anthropic", true)).toBe(false);
    expect(normalizeGroupOpenAIFast("openai", false)).toBe(false);
  });

  it("provides localized Ultra Fast switch labels naming the supported models", () => {
    for (const locale of [zh, en]) {
      expect(locale.groups.openaiFast).toMatchObject({
        forceUltrafast: expect.stringContaining("ultrafast"),
        ultrafastHint: expect.stringContaining("service_tier=ultrafast"),
      });
      expect(locale.groups.openaiFast.ultrafastHint).toContain("GPT-6 Astra");
      expect(locale.groups.openaiFast.ultrafastHint).toContain("GPT-6.1 Sol");
    }
  });

  it("provides localized switch labels", () => {
    expect(zh.groups.openaiFast).toMatchObject({
      title: expect.any(String),
      force: expect.any(String),
      hint: expect.stringContaining("service_tier=priority"),
      free: expect.any(String),
      freeHint: expect.stringContaining("Standard"),
    });
    expect(en.groups.openaiFast).toMatchObject({
      title: expect.any(String),
      force: expect.any(String),
      hint: expect.stringContaining("service_tier=priority"),
      free: expect.any(String),
      freeHint: expect.stringContaining("Standard"),
    });
  });
});
