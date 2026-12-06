import { test } from "node:test";
import assert from "node:assert/strict";

import { clockText } from "./app.mjs";

test("the clock reads as Home shows it", () => {
  const cases = [
    [new Date(2026, 11, 5, 10, 42), "10:42", "Saturday, 5 December"],
    [new Date(2026, 11, 5, 0, 5), "12:05", "Saturday, 5 December"], // midnight is 12, not 0
    [new Date(2026, 11, 5, 12, 0), "12:00", "Saturday, 5 December"],
    [new Date(2026, 11, 5, 19, 59), "7:59", "Saturday, 5 December"],
    [new Date(2027, 0, 1, 7, 15), "7:15", "Friday, 1 January"],
  ];

  for (const [d, time, date] of cases) {
    assert.deepEqual(clockText(d), { time, date }, d.toString());
  }
});
