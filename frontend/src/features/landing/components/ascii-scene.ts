import { gsap } from "gsap"
import type { Object3D } from "three"
import {
  AmbientLight,
  BoxGeometry,
  CanvasTexture,
  CapsuleGeometry,
  CylinderGeometry,
  DirectionalLight,
  Fog,
  Group,
  LinearFilter,
  LinearSRGBColorSpace,
  Mesh,
  MeshLambertMaterial,
  OrthographicCamera,
  PerspectiveCamera,
  PlaneGeometry,
  Scene,
  ShaderMaterial,
  SphereGeometry,
  Vector2,
  Vector3,
  WebGLRenderTarget,
  WebGLRenderer,
} from "three"

import { BACKGROUND, INK } from "./ascii-scene-colors"

// Sparse to dense: index 0 is empty background, the last glyph is a lit highlight.
const GLYPHS = " .:-=+*x%#@"
const CELL = { start: 30, desktop: 7, mobile: 6 }
// One gait cycle (two steps) takes this many seconds: a slow, supported walk.
const STRIDE_SECONDS = 2.6
// The walk is slow, so 30 frames a second look the same as 60 at half the work.
const FRAME_SECONDS = 1 / 30

const fullscreenVertex = /* glsl */ `
  void main() {
    gl_Position = vec4(position.xy, 0.0, 1.0);
  }
`

// Prints the low-resolution render as glyphs over a faint halftone dot field.
const asciiFragment = /* glsl */ `
  uniform sampler2D uScene;
  uniform sampler2D uAtlas;
  uniform vec2 uResolution;
  uniform float uCell;
  uniform float uGlyphs;
  uniform vec3 uBackground;
  uniform vec3 uInk;

  float hash(vec2 p) {
    p = fract(p * vec2(123.34, 456.21));
    p += dot(p, p + 45.32);
    return fract(p.x * p.y);
  }

  void main() {
    vec2 cell = floor(gl_FragCoord.xy / uCell);
    // Lift the mid-tones so shading spreads across the whole glyph ramp.
    float lit = pow(texture2D(uScene, (cell + 0.5) * uCell / uResolution).r, 0.8);
    float dots = 0.1 + 0.05 * hash(cell);
    float brightness = max(lit, dots);
    float glyph = floor(clamp(brightness, 0.0, 0.999) * uGlyphs);
    vec2 local = fract(gl_FragCoord.xy / uCell);
    float ink = texture2D(uAtlas, vec2((glyph + local.x) / uGlyphs, local.y)).r;
    // Faint glyphs in the open background, full ink where the figure is lit.
    float strength = ink * mix(0.28, 1.0, smoothstep(0.12, 0.5, brightness));
    gl_FragColor = vec4(mix(uBackground, uInk, strength), 1.0);
  }
`

function glyphAtlas() {
  const size = 64
  const canvas = document.createElement("canvas")
  canvas.width = size * GLYPHS.length
  canvas.height = size
  const context = canvas.getContext("2d")!
  context.fillStyle = "#fff"
  context.font = `700 ${size * 1.08}px ui-monospace, Menlo, Consolas, monospace`
  context.textAlign = "center"
  context.textBaseline = "middle"
  ;[...GLYPHS].forEach((glyph, i) => {
    context.fillText(glyph, size * i + size / 2, size * 0.56)
  })
  return canvas
}

// Without a real GPU (software rendering: old machines, headless browsers) each
// frame takes long enough to block the page, so the figure is drawn once, still.
function hasFastGpu() {
  const gl = document
    .createElement("canvas")
    .getContext("webgl2", { failIfMajorPerformanceCaveat: true })
  gl?.getExtension("WEBGL_lose_context")?.loseContext()
  return gl !== null
}

/**
 * Draws the walking figure into `host` and keeps it animated until the returned
 * cleanup runs. Loaded on demand, so three.js stays out of the main bundle.
 */
export function mountAsciiScene(host: HTMLElement) {
  const still =
    window.matchMedia("(prefers-reduced-motion: reduce)").matches ||
    !hasFastGpu()
  const pixelRatio = Math.min(window.devicePixelRatio, 2)

  const renderer = new WebGLRenderer({ antialias: false })
  renderer.setPixelRatio(pixelRatio)
  // The glyph shader writes display colours directly.
  renderer.outputColorSpace = LinearSRGBColorSpace
  renderer.setClearColor(0x000000)
  Object.assign(renderer.domElement.style, {
    position: "absolute",
    inset: "0",
    width: "100%",
    height: "100%",
  })
  renderer.domElement.setAttribute("aria-hidden", "true")
  host.appendChild(renderer.domElement)

  // Scene
  const scene = new Scene()
  scene.fog = new Fog(0x000000, 6, 13)
  scene.add(new AmbientLight(0xffffff, 0.5))
  const sun = new DirectionalLight(0xffffff, 2.8)
  sun.position.set(2, 5, 4)
  scene.add(sun)
  const rim = new DirectionalLight(0xffffff, 1.2)
  rim.position.set(-4, 2, -3)
  scene.add(rim)

  const body = new MeshLambertMaterial({ color: 0xffffff })
  const steel = new MeshLambertMaterial({ color: 0xd8d8d8 })
  const floor = new MeshLambertMaterial({ color: 0x505050 })
  const geometries: Array<{ dispose: () => void }> = []
  const track = <T extends { dispose: () => void }>(geometry: T) => {
    geometries.push(geometry)
    return geometry
  }

  const ground = new Mesh(track(new PlaneGeometry(14, 8)), floor)
  ground.rotation.x = -Math.PI / 2
  scene.add(ground)

  // Parallel bars along the walking direction (x).
  const barLength = 5.6
  const barHeight = 0.92
  const barGap = 0.36
  for (const z of [-barGap, barGap]) {
    const rail = new Mesh(
      track(new CylinderGeometry(0.025, 0.025, barLength, 10)),
      steel
    )
    rail.rotation.z = Math.PI / 2
    rail.position.set(0, barHeight, z)
    scene.add(rail)
    for (const x of [-2.65, -0.9, 0.9, 2.65]) {
      const post = new Mesh(
        track(new CylinderGeometry(0.03, 0.035, barHeight, 10)),
        steel
      )
      post.position.set(x, barHeight / 2, z)
      scene.add(post)
    }
  }

  // A jointed figure. Each limb hangs from a pivot so joint angles are rotations.
  const limb = (length: number, radius: number) => {
    const pivot = new Group()
    const mesh = new Mesh(
      track(new CapsuleGeometry(radius, length - radius * 2, 6, 14)),
      body
    )
    mesh.position.y = -length / 2
    pivot.add(mesh)
    const end = new Group()
    end.position.y = -length
    pivot.add(end)
    return { pivot, end }
  }
  const attach = (
    parent: Object3D,
    child: Object3D,
    x: number,
    y: number,
    z: number
  ) => {
    child.position.set(x, y, z)
    parent.add(child)
  }

  const figure = new Group()
  scene.add(figure)
  const pelvis = new Group()
  figure.add(pelvis)

  const torso = new Mesh(track(new CapsuleGeometry(0.14, 0.32, 6, 16)), body)
  torso.position.y = 0.3
  torso.scale.set(1, 1, 0.75)
  pelvis.add(torso)
  const head = new Mesh(track(new SphereGeometry(0.11, 24, 16)), body)
  head.position.y = 0.72
  pelvis.add(head)

  const legs = [-1, 1].map((side) => {
    const thigh = limb(0.44, 0.065)
    const shin = limb(0.43, 0.052)
    const foot = new Mesh(track(new BoxGeometry(0.1, 0.06, 0.24)), body)
    attach(pelvis, thigh.pivot, side * 0.09, 0, 0)
    thigh.end.add(shin.pivot)
    attach(shin.end, foot, 0, -0.02, 0.06)
    return { thigh: thigh.pivot, shin: shin.pivot }
  })

  // Arms reach down to the bars, slightly forward of the hips.
  const arms = [-1, 1].map((side) => {
    const upper = limb(0.3, 0.048)
    const fore = limb(0.27, 0.042)
    attach(pelvis, upper.pivot, side * 0.2, 0.5, 0)
    upper.pivot.rotation.set(-0.35, 0, side * 0.32)
    upper.end.add(fore.pivot)
    fore.pivot.rotation.set(-0.55, 0, side * -0.12)
    return upper.pivot
  })

  // Face along the bars, toward +x.
  figure.rotation.y = Math.PI / 2
  const hipHeight = 0.9

  // One gait cycle: hips swing opposite each other; the knee flexes most
  // in swing and stays slightly bent in stance, as in a careful walk.
  const pose = (phase: number) => {
    legs.forEach(({ thigh, shin }, i) => {
      const p = phase + i * Math.PI
      thigh.rotation.x = -0.36 * Math.sin(p)
      shin.rotation.x = 0.12 + 0.75 * Math.max(0, Math.cos(p - 0.5)) ** 2
    })
    arms.forEach((arm, i) => {
      arm.rotation.x = -0.35 + 0.06 * Math.sin(phase + i * Math.PI)
    })
    pelvis.position.y = hipHeight + 0.018 * Math.cos(phase * 2)
    pelvis.rotation.z = 0.03 * Math.sin(phase)
  }
  pose(0.6)

  const camera = new PerspectiveCamera(34, 1, 0.1, 30)
  const target = new Vector3(0, 0.82, 0)
  const placeCamera = (orbit: number, lift: number) => {
    const aspect = camera.aspect
    const wide = aspect > 1.8
    const distance = aspect < 0.9 ? 5.2 : aspect < 1.2 ? 4.1 : 3.9
    // A wide band looks straight across the bars so they sit level and
    // centred; any oblique angle pushes one end out of frame.
    const angle = (wide ? 0 : 0.95) + orbit * (wide ? 0.4 : 1)
    camera.position.set(
      Math.sin(angle) * distance,
      1.25 + lift,
      Math.cos(angle) * distance
    )
    camera.lookAt(target)
  }

  // Glyph pass. Colours go in as raw sRGB, bypassing three's colour management.
  const rgb = (hex: string) =>
    new Vector3(
      ...[1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    )
  const sceneTarget = new WebGLRenderTarget(1, 1, {
    minFilter: LinearFilter,
    magFilter: LinearFilter,
  })
  const atlas = new CanvasTexture(glyphAtlas())
  atlas.generateMipmaps = false
  atlas.minFilter = LinearFilter
  const asciiMaterial = new ShaderMaterial({
    vertexShader: fullscreenVertex,
    fragmentShader: asciiFragment,
    uniforms: {
      uScene: { value: sceneTarget.texture },
      uAtlas: { value: atlas },
      uResolution: { value: new Vector2(1, 1) },
      uCell: { value: 1 },
      uGlyphs: { value: GLYPHS.length },
      uBackground: { value: rgb(BACKGROUND) },
      uInk: { value: rgb(INK) },
    },
  })
  const quad = track(new PlaneGeometry(2, 2))
  const asciiScene = new Scene()
  asciiScene.add(new Mesh(quad, asciiMaterial))
  const screenCamera = new OrthographicCamera(-1, 1, 1, -1, 0, 1)

  const finalCell = () => (host.clientWidth < 640 ? CELL.mobile : CELL.desktop)
  const state = { cell: still ? finalCell() : CELL.start }
  const pointer = { x: 0, y: 0 }
  const view = { orbit: 0, lift: 0 }

  // The glyph size can change every frame (the intro), so only the uniform
  // follows it; the scene texture is sized once per layout, for the final glyphs.
  const setCell = () => {
    asciiMaterial.uniforms.uCell.value = Math.round(state.cell * pixelRatio)
  }

  const layout = () => {
    const width = host.clientWidth
    const height = host.clientHeight
    renderer.setSize(width, height, false)
    camera.aspect = width / height
    camera.updateProjectionMatrix()
    const cell = Math.round(finalCell() * pixelRatio)
    const columns = Math.ceil((width * pixelRatio) / cell)
    const rows = Math.ceil((height * pixelRatio) / cell)
    // Two texels per cell: sampling a cell centre averages four, which
    // keeps thin rails and limbs from flickering.
    sceneTarget.setSize(columns * 2, rows * 2)
    asciiMaterial.uniforms.uResolution.value.set(
      width * pixelRatio,
      height * pixelRatio
    )
    setCell()
  }

  const render = () => {
    placeCamera(view.orbit, view.lift)
    renderer.setRenderTarget(sceneTarget)
    renderer.render(scene, camera)
    renderer.setRenderTarget(null)
    renderer.render(asciiScene, screenCamera)
  }

  layout()

  // The opening: the print sharpens from coarse blocks to fine type.
  const intro = gsap.timeline({ paused: still })
  intro.to(state, {
    cell: finalCell(),
    duration: 1.8,
    ease: "power3.inOut",
    onUpdate: setCell,
  })

  const resizeObserver = new ResizeObserver(() => {
    if (!intro.isActive()) state.cell = finalCell()
    layout()
    if (still) render()
  })
  resizeObserver.observe(host)

  const onPointerMove = (event: PointerEvent) => {
    pointer.x = (event.clientX / window.innerWidth - 0.5) * 2
    pointer.y = (event.clientY / window.innerHeight - 0.5) * 2
  }
  window.addEventListener("pointermove", onPointerMove)

  let visible = true
  const visibility = new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting
  })
  visibility.observe(host)

  // gsap.ticker passes elapsed seconds.
  let lastFrame = -Infinity
  const tick = (seconds: number) => {
    if (!visible || seconds - lastFrame < FRAME_SECONDS * 0.9) return
    lastFrame = seconds
    pose((seconds / STRIDE_SECONDS) * Math.PI * 2)
    view.orbit += (pointer.x * 0.35 - view.orbit) * 0.04
    view.lift += (pointer.y * 0.4 - view.lift) * 0.04
    render()
  }

  if (still) render()
  else gsap.ticker.add(tick)

  const cleanup = () => {
    intro.kill()
    gsap.ticker.remove(tick)
    resizeObserver.disconnect()
    visibility.disconnect()
    window.removeEventListener("pointermove", onPointerMove)
    geometries.forEach((geometry) => geometry.dispose())
    body.dispose()
    steel.dispose()
    floor.dispose()
    sceneTarget.dispose()
    atlas.dispose()
    asciiMaterial.dispose()
    renderer.dispose()
    renderer.domElement.remove()
  }
  return cleanup
}
