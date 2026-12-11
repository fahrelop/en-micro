import { describe, expect, it } from "vitest";
import { ago, bytes, compact, dateTime, duration, ms, num, pct, usd } from "./format";
import { campaignActions } from "@/components/domain";

describe("format", () => {
  it("num and compact", () => {
    expect(num(18400231)).toBe("18,400,231");
    expect(num(null)).toBe("—");
    expect(compact(18400231)).toBe("18.4M");
    expect(compact(12250000)).toBe("12.3M");
    expect(compact(120000000)).toBe("120M");
    expect(compact(950)).toBe("950");
    expect(compact(1500)).toBe("1.5k");
  });
  it("bytes", () => {
    expect(bytes(512)).toBe("512 B");
    expect(bytes(81234567)).toBe("77 MB");
    expect(bytes(1536)).toBe("1.5 KB");
  });
  it("usd", () => {
    expect(usd(0.428)).toBe("$0.428");
    expect(usd(92.1)).toBe("$92.10");
    expect(usd(540, 0)).toBe("$540");
  });
  it("pct", () => {
    expect(pct(1, 4)).toBe("25.0%");
    expect(pct(1, 0)).toBe("—");
  });
  it("duration", () => {
    expect(duration(11520)).toBe("3h 12m");
    expect(duration(45)).toBe("45s");
    expect(duration(3 * 86400 + 7200)).toBe("3d 2h");
    expect(duration(null)).toBe("—");
  });
  it("ago and dateTime", () => {
    const now = Date.parse("2026-12-11T12:00:00Z");
    expect(ago("2026-12-11T11:57:00Z", now)).toBe("3 min ago");
    expect(ago("2026-12-11T11:59:58Z", now)).toBe("just now");
    expect(ago("2026-12-08T12:00:00Z", now)).toBe("3 d ago");
    expect(dateTime("2026-12-11T10:04:10Z")).toBe("2026-12-11 10:04 UTC");
  });
  it("ms", () => {
    expect(ms(412)).toBe("412 ms");
    expect(ms(8012)).toBe("8.01 s");
  });
});

describe("campaignActions", () => {
  it("matches the documented state machine", () => {
    expect(campaignActions("running")).toEqual({ pause: true, resume: false, stop: true });
    expect(campaignActions("paused")).toEqual({ pause: false, resume: true, stop: true });
    expect(campaignActions("queued")).toEqual({ pause: true, resume: false, stop: true });
    for (const s of ["stopping", "stopped", "completed", "failed"] as const) {
      expect(campaignActions(s)).toEqual({ pause: false, resume: false, stop: false });
    }
  });
});
