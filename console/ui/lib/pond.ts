// The sign-in page's background, Breathe, as Patrick approved it on Chat's page (patai_chat lib/pond.ts, from which this
// is copied): flat hairline rings around the form, in low contrast, every tenth three of them brighter, as the rings of
// patai's mark. They stay where they are and only fade up and down, once
// every 10 seconds; pressing Sign in brightens them for a moment. Nothing crosses the screen or comes toward the viewer:
// rings spreading across a plane seen at an angle made Patrick motion sick. One fragment shader on raw WebGL, so it costs
// a few kilobytes and no library, and the page loads it only after the form is up (components/sign-in-backdrop.tsx).
//
// It draws at most 30 frames a second and none while the page is hidden. With motion reduced it draws one still frame.
// Its colours are the page's --canvas and --ink, read again whenever the system's light or dark changes.

const VERTEX = "attribute vec2 p; void main() { gl_Position = vec4(p, 0.0, 1.0); }"

// Rings are `gap` CSS pixels apart around the middle of the screen; of every EVERY, the 1st to 3rd are the bright ones.
// They fade out toward the corners. `t` is the clock in seconds, `sent` the seconds since Sign in was pressed or -1.
const FRAGMENT = `#extension GL_OES_standard_derivatives : enable
precision highp float;
uniform vec2 res;
uniform float px;
uniform float gap;
uniform float t;
uniform float sent;
uniform vec3 bg;
uniform vec3 fg;
uniform float ink;

const float TAU = 6.2831853;
const float BREATH = 10.0;
const float EVERY = 10.0;
const float LO = 0.075;
const float HI = 0.22;

void main() {
  vec2 p = (gl_FragCoord.xy - 0.5 * res) / px;
  float r = length(p);
  float far = 0.5 * length(res / px);
  float ph = r / gap;
  float w = fwidth(ph);
  float hw = 0.5 * w * px;
  float line = 1.0 - smoothstep(max(hw - 0.5 * w, 0.0), hw + 0.5 * w, abs(fract(ph + 0.5) - 0.5));
  float n = floor(ph + 0.5);
  float lit = step(0.5, n) * step(mod(n - 1.0, EVERY), 2.5);
  float fade = smoothstep(0.5, 1.0, ph) * (1.0 - smoothstep(0.3 * far, far, r));
  float breath = 0.6 + 0.4 * (0.5 - 0.5 * cos(TAU * t / BREATH));
  float press = sent < 0.0 ? 0.0 : smoothstep(0.0, 0.3, sent) * exp(-sent / 1.4);
  float a = line * fade * mix(LO, HI, lit) * breath * (1.0 + 1.2 * press);
  gl_FragColor = vec4(mix(bg, fg, a * ink), 1.0);
}`

// The clock starts at the bottom of a breath, so the rings come up as the canvas fades in; a still frame is the top.
export const START = 0
export const STILL = 5

// Drawing-buffer pixels per CSS pixel: the screen's, but at most 2, and fewer on a big screen, so a large iPad draws
// about three million pixels a frame rather than five and a half.
export const BUDGET = 3_000_000
export function pixelScale(width: number, height: number, ratio: number): number {
  const area = Math.max(1, width * height)
  return Math.max(0.5, Math.min(ratio, 2, Math.sqrt(BUDGET / area)))
}

// CSS pixels between rings: 20 on a phone, up to 40 on a big screen.
export function gapFor(width: number, height: number): number {
  return Math.min(40, Math.max(20, 0.024 * Math.hypot(width, height)))
}

// "#rrggbb" as three numbers from 0 to 1, or null.
export function rgb(hex: string): [number, number, number] | null {
  const match = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex.trim())
  if (!match) return null
  return [match[1], match[2], match[3]].map((part) => Number.parseInt(part ?? "0", 16) / 255) as [
    number,
    number,
    number,
  ]
}

export type Pond = {
  // Motion reduced: one still frame, and Sign in doesn't brighten it. Otherwise it breathes.
  still(still: boolean): void
  // The rings brighten for a moment, as when Sign in is pressed.
  sent(): void
  stop(): void
}

// Starts drawing on the canvas, or returns null where WebGL can't: the page is then plain.
export function pond(canvas: HTMLCanvasElement, still: boolean): Pond | null {
  const gl = canvas.getContext("webgl", {
    alpha: false,
    antialias: false,
    depth: false,
    stencil: false,
    powerPreference: "low-power",
  })
  if (!gl?.getExtension("OES_standard_derivatives")) return null
  const program = gl.createProgram()
  for (const [type, source] of [
    [gl.VERTEX_SHADER, VERTEX],
    [gl.FRAGMENT_SHADER, FRAGMENT],
  ] as const) {
    const shader = gl.createShader(type)
    if (!shader) return null
    gl.shaderSource(shader, source)
    gl.compileShader(shader)
    gl.attachShader(program, shader)
  }
  gl.linkProgram(program)
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return null
  gl.useProgram(program)
  // One triangle over the whole screen.
  gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer())
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW)
  gl.enableVertexAttribArray(0)
  gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0)
  const at = (name: string) => gl.getUniformLocation(program, name)
  const u = {
    res: at("res"),
    px: at("px"),
    gap: at("gap"),
    t: at("t"),
    sent: at("sent"),
    bg: at("bg"),
    fg: at("fg"),
    ink: at("ink"),
  }

  let moving = !still
  let clock = START
  let pressed = -1
  let frame = 0
  let last = 0

  const scheme = window.matchMedia("(prefers-color-scheme: dark)")

  function colours() {
    const style = getComputedStyle(canvas)
    const dark = scheme.matches
    gl?.uniform3fv(u.bg, rgb(style.getPropertyValue("--canvas")) ?? (dark ? [0.06, 0.06, 0.06] : [0.97, 0.97, 0.97]))
    gl?.uniform3fv(u.fg, rgb(style.getPropertyValue("--ink")) ?? (dark ? [0.94, 0.94, 0.94] : [0.11, 0.11, 0.11]))
    gl?.uniform1f(u.ink, dark ? 1 : 0.9)
  }

  function draw() {
    if (!gl || gl.isContextLost()) return
    const width = canvas.clientWidth
    const height = canvas.clientHeight
    const scale = pixelScale(width, height, window.devicePixelRatio || 1)
    const w = Math.max(1, Math.round(width * scale))
    const h = Math.max(1, Math.round(height * scale))
    if (canvas.width !== w || canvas.height !== h) {
      canvas.width = w
      canvas.height = h
      gl.viewport(0, 0, w, h)
    }
    gl.uniform2f(u.res, w, h)
    gl.uniform1f(u.px, scale)
    gl.uniform1f(u.gap, gapFor(width, height))
    gl.uniform1f(u.t, moving ? clock : STILL)
    const since = clock - pressed
    gl.uniform1f(u.sent, moving && pressed >= 0 && since < 8 ? since : -1)
    gl.drawArrays(gl.TRIANGLES, 0, 3)
  }

  function tick(now: number) {
    frame = requestAnimationFrame(tick)
    // At most 30 a second: the breath is slow enough that more wouldn't show.
    if (last && now - last < 1000 / 30 - 2) return
    clock += last ? Math.min(now - last, 100) / 1000 : 0
    last = now
    draw()
  }

  function run() {
    cancelAnimationFrame(frame)
    last = 0
    if (moving && !document.hidden) frame = requestAnimationFrame(tick)
    else draw()
  }

  const shown = () => run()
  const resized = () => {
    if (!moving) draw()
  }
  // The console follows the system's light or dark: the colours follow it too.
  const themed = () => {
    colours()
    if (!moving) draw()
  }
  // A lost context isn't brought back: the page goes plain.
  const lost = () => cancelAnimationFrame(frame)
  document.addEventListener("visibilitychange", shown)
  window.addEventListener("resize", resized)
  scheme.addEventListener("change", themed)
  canvas.addEventListener("webglcontextlost", lost)

  colours()
  run()

  return {
    still(still) {
      moving = !still
      run()
    },
    sent() {
      pressed = clock
    },
    stop() {
      cancelAnimationFrame(frame)
      document.removeEventListener("visibilitychange", shown)
      window.removeEventListener("resize", resized)
      scheme.removeEventListener("change", themed)
      canvas.removeEventListener("webglcontextlost", lost)
      gl.getExtension("WEBGL_lose_context")?.loseContext()
    },
  }
}
