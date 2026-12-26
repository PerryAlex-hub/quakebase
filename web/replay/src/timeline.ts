import { type Colors, fit, font } from "./canvas.ts";
import { type Data, lastStarted, type Request, SLOW, ticks } from "./model.ts";

const AXIS = 24;
const STRIP = 30;

export function createTimeline(canvas: HTMLCanvasElement, data: Data, users: Request[][]) {
  let colors: Colors;
  let pen: CanvasRenderingContext2D;
  let width = 0;
  let height = 0;
  const picture = document.createElement("canvas");
  const lane = Math.max(1, Math.min(6, 300 / data.users));
  const strips = [
    { text: "Migration", from: 0, to: data.migration, alarm: false },
    ...data.locks.map((lock) => ({ text: `${lock.mode} on ${lock.table}`, from: lock.from, to: lock.to, alarm: true })),
  ];
  const lanesTop = AXIS + strips.length * STRIP + 8;

  const toX = (time: number) => ((time - data.from) / (data.to - data.from)) * width;
  const toTime = (x: number) => data.from + (Math.min(width, Math.max(0, x)) / width) * (data.to - data.from);

  function resize(next: Colors) {
    colors = next;
    height = lanesTop + lane * data.users + 2;
    ({ pen, width } = fit(canvas, height));
    paint();
    picture.width = canvas.width;
    picture.height = canvas.height;
    picture.getContext("2d")!.drawImage(canvas, 0, 0);
  }

  function paint() {
    pen.clearRect(0, 0, width, height);
    pen.font = font(13);
    for (const tick of ticks(data.from, data.to, width / 80)) {
      const x = toX(tick);
      pen.fillStyle = colors.line;
      pen.fillRect(x, AXIS, 1, height - AXIS);
      pen.fillStyle = colors.soft;
      const text = `${tick / 1000}s`;
      const half = pen.measureText(text).width / 2;
      pen.textAlign = "center";
      pen.fillText(text, Math.min(width - half, Math.max(half, x)), 15);
    }

    strips.forEach((strip, index) => {
      const y = AXIS + index * STRIP + 4;
      const x = toX(strip.from);
      const size = Math.max(3, toX(strip.to) - x);
      pen.fillStyle = strip.alarm ? colors.alarm : colors.ink;
      pen.fillRect(x, y, size, STRIP - 8);
      pen.font = font(13, 600);
      pen.textAlign = "left";
      const text = pen.measureText(strip.text).width;
      const inside = text + 16 < size;
      const after = x + size + 6;
      const outside = after + text < width ? after : x - text - 6;
      pen.fillStyle = inside ? (strip.alarm ? "#fff" : colors.paper) : colors.ink;
      pen.fillText(strip.text, inside ? x + 8 : outside, y + 16);
    });

    users.forEach((requests, user) => {
      const y = lanesTop + user * lane;
      const thick = Math.max(1, lane - 1);
      for (const request of requests) {
        const took = request.end - request.start;
        const alarming = request.error !== "" || took > data.limit;
        pen.fillStyle = alarming ? colors.alarm : took > SLOW ? colors.pale : colors.ink;
        const x = toX(request.start);
        pen.fillRect(x, y, Math.max(1.5, toX(request.end) - x), thick);
      }
    });
  }

  function draw(time: number) {
    const x = toX(time);
    pen.clearRect(0, 0, width, height);
    pen.drawImage(picture, 0, 0, width, height);
    pen.globalAlpha = 0.72;
    pen.fillStyle = colors.paper;
    pen.fillRect(x, AXIS, width - x, height - AXIS);
    pen.globalAlpha = 1;
    pen.fillStyle = colors.ink;
    pen.fillRect(Math.min(width - 2, Math.max(0, x - 1)), AXIS - 4, 2, height);
  }

  function find(x: number, y: number): Request | undefined {
    const requests = users[Math.floor((y - lanesTop) / lane)];
    if (y < lanesTop || !requests) return;
    const time = toTime(x);
    const reach = toTime(x + 12) - time;
    const at = lastStarted(requests, time);
    const away = (r: Request) => Math.max(r.start - time, time - r.end, 0);
    return [requests[at], requests[at + 1]]
      .filter((r): r is Request => r !== undefined && away(r) <= reach)
      .sort((a, b) => away(a) - away(b))[0];
  }

  return { resize, draw, find, toTime };
}
