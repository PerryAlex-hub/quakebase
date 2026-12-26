import { type Colors, fit, font } from "./canvas.ts";
import { type Data, momentOf, type Place, type Request } from "./model.ts";

const TOP = 44;
const BOTTOM = 20;

type Point = { x: number; y: number };

export function createStage(canvas: HTMLCanvasElement, data: Data, users: Request[][]) {
  let colors: Colors;
  let pen: CanvasRenderingContext2D;
  let width = 0;
  let height = 0;
  let gate = 0;
  let table = 0;
  let spacing = 0;
  let perColumn = 1;

  function resize(next: Colors) {
    colors = next;
    height = canvas.clientWidth < 520 ? 280 : 340;
    ({ pen, width } = fit(canvas, height));
    table = width - Math.max(84, width * 0.17);
    gate = table - Math.max(18, width * 0.04);
    const room = height - TOP - BOTTOM;
    spacing = 26;
    do {
      spacing *= 0.95;
      perColumn = Math.max(1, Math.floor(room / spacing));
    } while (Math.ceil(data.users / perColumn) * spacing > width * 0.27 && spacing > 3);
  }

  const cell = (index: number): Point => ({
    x: Math.floor(index / perColumn) * spacing,
    y: TOP + (index % perColumn) * spacing + spacing / 2,
  });

  function place(where: Place, user: number, request?: Request): Point {
    const home = cell(user);
    if (where === "home") return { x: home.x + spacing / 2, y: home.y };
    if (where === "table") return { x: table - 2, y: home.y };
    const spot = cell(request?.slot ?? 0);
    return { x: gate - spot.x - spacing / 2 - 6, y: spot.y };
  }

  function label(text: string, x: number, align: CanvasTextAlign, color = colors.soft) {
    pen.font = font(14, 600);
    pen.textAlign = align;
    pen.fillStyle = color;
    pen.fillText(text, x, 24);
  }

  function drawTable() {
    const bottom = height - BOTTOM;
    const depth = 12;
    const right = width;
    pen.fillStyle = colors.ink;
    pen.fillRect(table, TOP, right - table, bottom - TOP);
    pen.strokeStyle = colors.paper;
    pen.lineWidth = 1;
    pen.globalAlpha = 0.35;
    for (let y = TOP + depth * 2; y < bottom; y += depth * 2) {
      pen.beginPath();
      pen.moveTo(table, y);
      pen.lineTo(right, y);
      pen.stroke();
    }
    pen.beginPath();
    pen.moveTo(table + (right - table) * 0.38, TOP);
    pen.lineTo(table + (right - table) * 0.38, bottom);
    pen.stroke();
    pen.globalAlpha = 1;
  }

  function drawGate(closed: boolean) {
    const bottom = height - BOTTOM;
    pen.fillStyle = closed ? colors.alarm : colors.line;
    pen.fillRect(gate, TOP, closed ? 7 : 2, closed ? bottom - TOP : 14);
    if (!closed) pen.fillRect(gate, bottom - 14, 2, 14);
  }

  function drawUser(user: number, time: number) {
    const now = momentOf(users[user]!, time, data.limit);
    const from = place(now.from, user, now.request);
    const to = place(now.to, user, now.request);
    const ease = now.progress * now.progress * (3 - 2 * now.progress);
    const x = from.x + (to.x - from.x) * ease;
    const y = from.y + (to.y - from.y) * ease;
    const size = Math.max(1.5, spacing * 0.3);

    if (now.state === "failed") {
      pen.strokeStyle = colors.alarm;
      pen.lineWidth = 2.5;
      pen.beginPath();
      pen.moveTo(x - size, y - size);
      pen.lineTo(x + size, y + size);
      pen.moveTo(x + size, y - size);
      pen.lineTo(x - size, y + size);
      pen.stroke();
      return;
    }
    pen.beginPath();
    pen.arc(x, y, size, 0, Math.PI * 2);
    if (now.state === "waiting") {
      pen.fillStyle = colors.paper;
      pen.fill();
      pen.strokeStyle = colors.alarm;
      pen.lineWidth = 2.5;
      pen.stroke();
      return;
    }
    pen.fillStyle = now.state === "stuck" ? colors.alarm : colors.ink;
    pen.fill();
  }

  function draw(time: number) {
    const lock = data.locks.find((held) => time >= held.from && time <= held.to);
    pen.clearRect(0, 0, width, height);
    label("Users", 0, "left");
    label(lock ? `"${lock.table}" table` : "Database", width, "right");
    if (lock) label("Locked", gate - 6, "right", colors.alarm);
    drawTable();
    drawGate(lock !== undefined);
    for (let user = 0; user < users.length; user++) drawUser(user, time);
  }

  return { resize, draw };
}
