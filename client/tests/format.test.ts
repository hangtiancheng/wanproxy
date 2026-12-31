import test from "node:test";
import assert from "node:assert/strict";
import { formatBytes, formatMs, formatRatio } from "../src/lib/format.ts";

test("binary sizes preserve signs and unit boundaries", () => {
  assert.equal(formatBytes(1023), "1023 B");
  assert.equal(formatBytes(-1048576), "-1.0 MiB");
  assert.equal(formatBytes(Infinity), "-");
});
test("unavailable values differ from zero", () => {
  assert.equal(formatRatio(null), "-");
  assert.equal(formatRatio(0), "0");
  assert.equal(formatRatio(0.25), "1/4.0");
  assert.equal(formatMs(1250), "1.25 s");
});
