export type Check = { name: string; status: "passed" | "failed" | "skipped"; lines: string[] };
export type Lock = { table: string; mode: string; blocks: string; from: number; to: number };
export type Row = { query: string; normal: string; slowest: string; requests: number; failed: number };

export type Data = {
  name: string;
  users: number;
  limit: number;
  from: number;
  to: number;
  migration: number;
  queries: string[];
  errors: string[];
  requests: [user: number, query: number, start: number, took: number, error: number][];
  locks: Lock[];
  rows: Row[];
  checks: Check[];
};

export type Request = {
  user: number;
  query: string;
  start: number;
  end: number;
  error: string;
  slot: number;
};

export type State = "idle" | "moving" | "waiting" | "stuck" | "failed";
export type Place = "home" | "queue" | "table";
export type Moment = { state: State; from: Place; to: Place; progress: number; request?: Request };

export const SLOW = 50;
const LEG = 25;

export function prepare(data: Data): Request[][] {
  const users: Request[][] = Array.from({ length: data.users }, () => []);
  const all = data.requests
    .map(([user, query, start, took, error]) => ({
      user,
      query: data.queries[query] ?? "",
      start,
      end: start + took,
      error: data.errors[error] ?? "",
      slot: -1,
    }))
    .sort((a, b) => a.start - b.start);

  const slots: number[] = [];
  for (const request of all) {
    users[request.user]?.push(request);
    if (request.end - request.start <= SLOW) continue;
    const free = slots.findIndex((busyUntil) => busyUntil <= request.start);
    request.slot = free < 0 ? slots.length : free;
    slots[request.slot] = request.end;
  }
  return users;
}

export function lastStarted(requests: Request[], time: number): number {
  let low = 0;
  let high = requests.length;
  while (low < high) {
    const middle = (low + high) >> 1;
    if (requests[middle]!.start <= time) low = middle + 1;
    else high = middle;
  }
  return low - 1;
}

export function momentOf(requests: Request[], time: number, limit: number): Moment {
  const index = lastStarted(requests, time);
  const request = requests[index];
  if (!request) return { state: "idle", from: "home", to: "home", progress: 1 };

  const next = requests[index + 1];
  const gap = next ? next.start - request.end : LEG * 2;
  const leg = Math.max(0.001, Math.min(LEG, gap / 2));
  const age = time - request.start;
  const move = (state: State, from: Place, to: Place, since: number): Moment => ({
    state,
    from,
    to,
    progress: Math.min(1, Math.max(0, (time - since) / leg)),
    request,
  });

  const slow = request.slot >= 0;
  if (slow && time < request.end) {
    const state = age > limit ? "stuck" : age > SLOW ? "waiting" : "moving";
    return move(state, "home", "queue", request.start);
  }
  const outFrom = slow ? request.end : request.start;
  if (time < outFrom + leg) return move("moving", slow ? "queue" : "home", "table", outFrom);

  const backFrom = Math.max(outFrom + leg, request.end);
  const state = request.error && time >= request.end ? "failed" : time < backFrom + leg ? "moving" : "idle";
  return move(state, "table", "home", backFrom);
}

export function headline(data: Data, users: Request[][]): string {
  const during = users.map((requests) =>
    requests.filter((r) => r.end >= 0 && r.start <= data.migration).reduce((most, r) => Math.max(most, r.end - r.start), 0),
  );
  const stuck = during.filter((longest) => longest > data.limit).length;
  if (stuck > 0) {
    return `${stuck} of ${data.users} users got stuck, for up to ${duration(Math.max(...during))}`;
  }
  const sawErrors = users.filter((requests) => requests.some((r) => r.error !== "" && r.end >= 0)).length;
  if (sawErrors > 0) return `Nobody got stuck, but ${sawErrors} of ${data.users} users saw errors`;
  const problems = data.checks.some((check) => check.status === "failed");
  return problems ? "Nobody got stuck, but there are other problems" : "Nobody got stuck";
}

export function duration(ms: number): string {
  return Math.abs(ms) < 1000 ? `${Math.round(ms)}ms` : `${(ms / 1000).toFixed(2)}s`;
}

export function speeds(length: number): { options: number[]; start: number } {
  const options = [0.1, 0.25, 0.5, 1, 2, 5, 10];
  const wanted = length / 14000;
  const start = options.find((speed) => speed >= wanted) ?? 10;
  return { options, start };
}

export function ticks(from: number, to: number, most: number): number[] {
  const steps = [10, 50, 100, 200, 500, 1000, 2000, 5000, 10000, 30000, 60000, 300000, 600000];
  const step = steps.find((size) => (to - from) / size <= most) ?? 3600000;
  const result: number[] = [];
  for (let at = Math.ceil(from / step) * step; at <= to; at += step) result.push(at + 0);
  return result;
}
