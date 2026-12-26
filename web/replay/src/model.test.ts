import assert from "node:assert/strict";
import { test } from "node:test";
import { type Data, headline, momentOf, prepare, speeds, ticks } from "./model.ts";

function data(requests: Data["requests"], extra: Partial<Data> = {}): Data {
  return {
    name: "a.sql", users: 3, limit: 500, from: -1000, to: 3000, migration: 2000,
    queries: ["login"], errors: ["boom"], requests, locks: [], rows: [], checks: [], ...extra,
  };
}

test("a slow request goes home, queue, table, home", () => {
  const [requests] = prepare(data([[0, 0, 0, 1000, -1]]));
  const at = (time: number) => {
    const { state, from, to } = momentOf(requests!, time, 500);
    return [state, from, to].join(" ");
  };
  assert.equal(at(-1), "idle home home");
  assert.equal(at(10), "moving home queue");
  assert.equal(at(100), "waiting home queue");
  assert.equal(at(700), "stuck home queue");
  assert.equal(at(1010), "moving queue table");
  assert.equal(at(1030), "moving table home");
  assert.equal(at(2000), "idle table home");
});

test("a fast request never joins the queue", () => {
  const [requests] = prepare(data([[0, 0, 0, 1, -1]]));
  assert.equal(requests![0]!.slot, -1);
  assert.equal(momentOf(requests!, 5, 500).to, "table");
});

test("a failed request shows as failed only after it ends", () => {
  const [requests] = prepare(data([[0, 0, 0, 100, 0]]));
  assert.equal(momentOf(requests!, 90, 500).state, "waiting");
  assert.equal(momentOf(requests!, 400, 500).state, "failed");
});

test("users are always home when their next request starts", () => {
  const [requests] = prepare(data([[0, 0, 0, 1, -1], [0, 0, 11, 1, -1]]));
  const { to, progress } = momentOf(requests!, 10.999, 500);
  assert.equal(to, "home");
  assert.ok(progress > 0.99);
});

test("waiting requests get their own place and free it after", () => {
  const users = prepare(data([[0, 0, 0, 100, -1], [1, 0, 10, 300, -1], [2, 0, 200, 100, -1]]));
  assert.deepEqual(users.map((requests) => requests[0]!.slot), [0, 1, 0]);
});

test("the headline counts only users stuck during the migration", () => {
  const input = data([[0, 0, 100, 900, -1], [1, 0, -900, 800, -1], [2, 0, 5, 5, -1]]);
  assert.equal(headline(input, prepare(input)), "1 of 3 users got stuck, for up to 900ms");
  const calm = data([[0, 0, 0, 5, -1]], { checks: [{ name: "Data", status: "failed", lines: [] }] });
  assert.match(headline(calm, prepare(calm)), /other problems/);
  const broken = data([[0, 0, 2500, 5, 0], [1, 0, -900, 5, 0]]);
  assert.equal(headline(broken, prepare(broken)), "Nobody got stuck, but 1 of 3 users saw errors");
});

test("speeds and ticks fit the length", () => {
  assert.equal(speeds(4000).start, 0.5);
  assert.equal(speeds(600000).start, 10);
  assert.deepEqual(ticks(-1000, 3000, 5), [-1000, 0, 1000, 2000, 3000]);
});
