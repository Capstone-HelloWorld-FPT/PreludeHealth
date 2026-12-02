import { useEffect, useRef } from "react"

// Sparse to dense: index 0 is empty background, the last glyph is a lit highlight.
const GLYPHS = " .:-=+*x%#@"
// Printed like blue ink on paper: cobalt glyphs on a pale blue sheet.
const BACKGROUND = "#eef3ff"
const INK = "#1e4bff"
const CELL = { start: 30, desktop: 7, mobile: 6 }
// One gait cycle (two steps) takes this many seconds: a slow, supported walk.
const STRIDE_SECONDS = 2.6

const fullscreenVertex = /* glsl */ `
  void main() {
    gl_Position = vec4(position.xy, 0.0, 1.0);
  }
`

// Prints the low-resolution render as glyphs over a faint halftone dot field.
const asciiFragment = /* glsl */ `
  uniform sampler2D uScene;
  uniform sampler2D uAtlas;
  uniform vec2 uGrid;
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
    float lit = pow(texture2D(uScene, (cell + 0.5) / uGrid).r, 0.8);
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

/**
 * The hero image: a person practising walking between parallel bars, rendered
 * in three.js and printed as white ASCII characters on blue. The scene is drawn
 * into a small texture (two texels per character), then stamped with glyphs.
 */
export function AsciiRehab({ className }: { className?: string }) {
  const hostRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const host = hostRef.current
    if (!host) return
    let disposed = false
    let cleanup = () => {}

    // three.js needs the DOM, so it loads only in the browser.
    void Promise.all([import("three"), import("gsap")]).then(
      ([THREE, { gsap }]) => {
        if (disposed) return
        type Object3D = InstanceType<typeof THREE.Object3D>

        const reduceMotion = window.matchMedia(
          "(prefers-reduced-motion: reduce)"
        ).matches
        const pixelRatio = Math.min(window.devicePixelRatio, 2)

        const renderer = new THREE.WebGLRenderer({ antialias: false })
        renderer.setPixelRatio(pixelRatio)
        // The glyph shader writes display colours directly.
        renderer.outputColorSpace = THREE.LinearSRGBColorSpace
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
        const scene = new THREE.Scene()
        scene.fog = new THREE.Fog(0x000000, 6, 13)
        scene.add(new THREE.AmbientLight(0xffffff, 0.5))
        const sun = new THREE.DirectionalLight(0xffffff, 2.8)
        sun.position.set(2, 5, 4)
        scene.add(sun)
        const rim = new THREE.DirectionalLight(0xffffff, 1.2)
        rim.position.set(-4, 2, -3)
        scene.add(rim)

        const body = new THREE.MeshLambertMaterial({ color: 0xffffff })
        const steel = new THREE.MeshLambertMaterial({ color: 0xd8d8d8 })
        const floor = new THREE.MeshLambertMaterial({ color: 0x505050 })
        const geometries: Array<{ dispose: () => void }> = []
        const track = <T extends { dispose: () => void }>(geometry: T) => {
          geometries.push(geometry)
          return geometry
        }

        const ground = new THREE.Mesh(
          track(new THREE.PlaneGeometry(14, 8)),
          floor
        )
        ground.rotation.x = -Math.PI / 2
        scene.add(ground)

        // Parallel bars along the walking direction (x).
        const barLength = 5.6
        const barHeight = 0.92
        const barGap = 0.36
        for (const z of [-barGap, barGap]) {
          const rail = new THREE.Mesh(
            track(new THREE.CylinderGeometry(0.025, 0.025, barLength, 10)),
            steel
          )
          rail.rotation.z = Math.PI / 2
          rail.position.set(0, barHeight, z)
          scene.add(rail)
          for (const x of [-2.65, -0.9, 0.9, 2.65]) {
            const post = new THREE.Mesh(
              track(new THREE.CylinderGeometry(0.03, 0.035, barHeight, 10)),
              steel
            )
            post.position.set(x, barHeight / 2, z)
            scene.add(post)
          }
        }

        // A jointed figure. Each limb hangs from a pivot so joint angles are rotations.
        const limb = (length: number, radius: number) => {
          const pivot = new THREE.Group()
          const mesh = new THREE.Mesh(
            track(
              new THREE.CapsuleGeometry(radius, length - radius * 2, 6, 14)
            ),
            body
          )
          mesh.position.y = -length / 2
          pivot.add(mesh)
          const end = new THREE.Group()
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

        const figure = new THREE.Group()
        scene.add(figure)
        const pelvis = new THREE.Group()
        figure.add(pelvis)

        const torso = new THREE.Mesh(
          track(new THREE.CapsuleGeometry(0.14, 0.32, 6, 16)),
          body
        )
        torso.position.y = 0.3
        torso.scale.set(1, 1, 0.75)
        pelvis.add(torso)
        const head = new THREE.Mesh(
          track(new THREE.SphereGeometry(0.11, 24, 16)),
          body
        )
        head.position.y = 0.72
        pelvis.add(head)

        const legs = [-1, 1].map((side) => {
          const thigh = limb(0.44, 0.065)
          const shin = limb(0.43, 0.052)
          const foot = new THREE.Mesh(
            track(new THREE.BoxGeometry(0.1, 0.06, 0.24)),
            body
          )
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

        const camera = new THREE.PerspectiveCamera(34, 1, 0.1, 30)
        const target = new THREE.Vector3(0, 0.82, 0)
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
          new THREE.Vector3(
            ...[1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
          )
        const sceneTarget = new THREE.WebGLRenderTarget(1, 1, {
          minFilter: THREE.LinearFilter,
          magFilter: THREE.LinearFilter,
        })
        const atlas = new THREE.CanvasTexture(glyphAtlas())
        atlas.generateMipmaps = false
        atlas.minFilter = THREE.LinearFilter
        const asciiMaterial = new THREE.ShaderMaterial({
          vertexShader: fullscreenVertex,
          fragmentShader: asciiFragment,
          uniforms: {
            uScene: { value: sceneTarget.texture },
            uAtlas: { value: atlas },
            uGrid: { value: new THREE.Vector2(1, 1) },
            uCell: { value: 1 },
            uGlyphs: { value: GLYPHS.length },
            uBackground: { value: rgb(BACKGROUND) },
            uInk: { value: rgb(INK) },
          },
        })
        const quad = track(new THREE.PlaneGeometry(2, 2))
        const asciiScene = new THREE.Scene()
        asciiScene.add(new THREE.Mesh(quad, asciiMaterial))
        const screenCamera = new THREE.OrthographicCamera(-1, 1, 1, -1, 0, 1)

        const finalCell = () =>
          host.clientWidth < 640 ? CELL.mobile : CELL.desktop
        const state = { cell: reduceMotion ? finalCell() : CELL.start }
        const pointer = { x: 0, y: 0 }
        const view = { orbit: 0, lift: 0 }

        const layout = () => {
          const width = host.clientWidth
          const height = host.clientHeight
          renderer.setSize(width, height, false)
          camera.aspect = width / height
          camera.updateProjectionMatrix()
          const cell = Math.round(state.cell * pixelRatio)
          const columns = Math.ceil((width * pixelRatio) / cell)
          const rows = Math.ceil((height * pixelRatio) / cell)
          // Two texels per cell: sampling a cell centre averages four, which
          // keeps thin rails and limbs from flickering.
          sceneTarget.setSize(columns * 2, rows * 2)
          asciiMaterial.uniforms.uGrid.value.set(columns, rows)
          asciiMaterial.uniforms.uCell.value = cell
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
        const intro = gsap.timeline({ paused: reduceMotion })
        intro.to(state, {
          cell: finalCell(),
          duration: 1.8,
          ease: "power3.inOut",
          onUpdate: layout,
        })

        const resizeObserver = new ResizeObserver(() => {
          if (!intro.isActive()) state.cell = finalCell()
          layout()
          if (reduceMotion) render()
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
        const tick = (seconds: number) => {
          if (!visible) return
          pose((seconds / STRIDE_SECONDS) * Math.PI * 2)
          view.orbit += (pointer.x * 0.35 - view.orbit) * 0.04
          view.lift += (pointer.y * 0.4 - view.lift) * 0.04
          render()
        }

        if (reduceMotion) render()
        else gsap.ticker.add(tick)

        cleanup = () => {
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
      }
    )

    return () => {
      disposed = true
      cleanup()
    }
  }, [])

  return (
    <div
      ref={hostRef}
      className={className}
      style={{ backgroundColor: BACKGROUND }}
    />
  )
}
