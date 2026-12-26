export type Colors = { ink: string; soft: string; line: string; alarm: string; paper: string; pale: string };

export function readColors(): Colors {
  const probe = document.createElement("span");
  document.body.append(probe);
  const read = (name: string) => {
    probe.style.color = `var(--${name})`;
    return getComputedStyle(probe).color;
  };
  const colors = {
    ink: read("ink"), soft: read("soft"), line: read("line"),
    alarm: read("alarm"), paper: read("paper"), pale: read("pale"),
  };
  probe.remove();
  return colors;
}

export function fit(canvas: HTMLCanvasElement, height: number): { pen: CanvasRenderingContext2D; width: number } {
  const width = canvas.clientWidth;
  const ratio = window.devicePixelRatio || 1;
  canvas.style.height = `${height}px`;
  canvas.width = Math.round(width * ratio);
  canvas.height = Math.round(height * ratio);
  const pen = canvas.getContext("2d")!;
  pen.setTransform(ratio, 0, 0, ratio, 0, 0);
  return { pen, width };
}

export const font = (size: number, weight = 400) => `${weight} ${size}px "Helvetica Neue", Arial, system-ui, sans-serif`;
