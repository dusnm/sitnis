import { describe, expect, it } from "vitest";
import { exampleReceipt, verifyFields } from "./verifyGuide.ts";

describe("the example receipt", () => {
  it("fits a till’s 40 columns", () => {
    for (const l of exampleReceipt)
      if ("text" in l) expect(l.text.length).toBeLessThanOrEqual(40);
  });

  it("marks every field the portal asks for", () => {
    const marked = new Set(
      exampleReceipt.flatMap((l) => ("field" in l && l.field ? [l.field] : [])),
    );
    expect([...marked].sort()).toEqual(verifyFields.map((_, i) => i + 1));
  });
});
