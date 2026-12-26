import { readColors } from "./canvas.ts";
import { type Data, duration, headline, momentOf, prepare, speeds } from "./model.ts";
import { createStage } from "./stage.ts";
import { createTimeline } from "./timeline.ts";

const get = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;

function add<K extends keyof HTMLElementTagNameMap>(parent: Element, tag: K, text = "", className = "") {
  const element = document.createElement(tag);
  element.textContent = text;
  element.className = className;
  parent.append(element);
  return element;
}

const data: Data = JSON.parse(get("data").textContent);
const users = prepare(data);
const stage = createStage(get("stage"), data, users);
const timeline = createTimeline(get("timeline"), data, users);

const play = get<HTMLButtonElement>("play");
const seek = get<HTMLInputElement>("seek");
const speed = get<HTMLSelectElement>("speed");
const tip = get("tip");

let time = data.from;
let playing = false;
let last = 0;

function showText() {
  get("name").textContent = data.name;
  get("headline").textContent = headline(data, users);
  get("total").textContent = `of ${data.users}`;
  get("limit").textContent = `Over your ${duration(data.limit)} limit`;

  const choices = speeds(data.to - data.from);
  for (const option of choices.options) {
    add(speed, "option", option === 1 ? "Real speed" : option < 1 ? `${1 / option}x slower` : `${option}x faster`).value = String(option);
  }
  speed.value = String(choices.start);
  seek.min = String(data.from);
  seek.max = String(data.to);

  const words = { passed: "Passed", failed: "Problem", skipped: "Not checked" };
  for (const check of data.checks) {
    const box = add(get("checks"), "section", "", check.status);
    add(box, "h3", check.name);
    add(box, "p", words[check.status], "status");
    for (const line of check.lines) add(box, "p", line);
  }
  for (const row of data.rows) {
    const line = add(get("rows"), "tr");
    for (const value of [row.query, row.normal, row.slowest, row.requests, row.failed]) add(line, "td", String(value));
  }
}

function draw() {
  let waiting = 0;
  let longest = 0;
  for (const requests of users) {
    const { state, request } = momentOf(requests, time, data.limit);
    if (request && (state === "waiting" || state === "stuck")) {
      waiting++;
      longest = Math.max(longest, time - request.start);
    }
  }
  const phase = time < 0 ? "Before the migration" : time <= data.migration ? "Migration running" : "After the migration";
  get("waiting").textContent = String(waiting);
  get("readout").classList.toggle("alarm", longest > data.limit);
  get("longest").textContent = waiting > 0 ? `Longest wait so far: ${duration(longest)}` : "Nobody is waiting";
  get("phase").textContent = phase;
  get("clock").textContent = `${(time / 1000).toFixed(2)}s`;
  seek.value = String(time);
  seek.setAttribute("aria-valuetext", `${(time / 1000).toFixed(2)} seconds, ${phase}, ${waiting} waiting`);
  stage.draw(time);
  timeline.draw(time);
}

function setPlaying(on: boolean) {
  if (on && time >= data.to) time = data.from;
  playing = on;
  play.textContent = on ? "Pause" : "Play";
  last = performance.now();
  if (on) requestAnimationFrame(frame);
}

function frame(now: number) {
  if (!playing) return;
  time = Math.min(data.to, time + Math.max(0, now - last) * Number(speed.value));
  last = now;
  draw();
  if (time >= data.to) setPlaying(false);
  else requestAnimationFrame(frame);
}

function goTo(next: number) {
  setPlaying(false);
  time = next;
  draw();
}

function resize() {
  const colors = readColors();
  stage.resize(colors);
  timeline.resize(colors);
  draw();
}

function showTip(event: PointerEvent) {
  const request = timeline.find(event.offsetX, event.offsetY);
  tip.hidden = !request;
  if (!request) return;
  tip.replaceChildren();
  add(tip, "strong", duration(request.end - request.start));
  add(tip, "span", `${request.query}, user ${request.user + 1}`);
  add(tip, "span", `Started at ${(request.start / 1000).toFixed(2)}s`);
  if (request.error) add(tip, "span", request.error);
  tip.style.left = `${Math.max(8, Math.min(event.clientX + 14, innerWidth - tip.offsetWidth - 8))}px`;
  tip.style.top = `${Math.max(8, event.clientY - tip.offsetHeight - 14)}px`;
}

const chart = get("timeline");
play.addEventListener("click", () => setPlaying(!playing));
seek.addEventListener("input", () => goTo(Number(seek.value)));
chart.addEventListener("pointerdown", (event) => goTo(timeline.toTime(event.offsetX)));
chart.addEventListener("pointermove", (event) => {
  if (event.buttons > 0) goTo(timeline.toTime(event.offsetX));
  showTip(event);
});
chart.addEventListener("pointerleave", () => (tip.hidden = true));
matchMedia("(prefers-color-scheme: dark)").addEventListener("change", resize);

showText();
resize();
let width = innerWidth;
addEventListener("resize", () => {
  if (width === innerWidth) return;
  width = innerWidth;
  resize();
});
if (!matchMedia("(prefers-reduced-motion: reduce)").matches) setPlaying(true);
