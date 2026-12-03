import { useState } from "react"
import Cropper from "react-easy-crop"
import type { Area } from "react-easy-crop"
import { ZoomInIcon, ZoomOutIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Slider } from "@/components/ui/slider"

const MIN_ZOOM = 1
const MAX_ZOOM = 4
// The API stores 512px; twice that leaves it room to downscale cleanly...
const OUTPUT_SIZE = 1024

/** Lets the user frame a chosen image in a circle, then hands back the square crop. */
export function AvatarCropper({
  source,
  onCancel,
  onCropped,
}: {
  source: { url: string; name: string } | null
  onCancel: () => void
  onCropped: (file: File) => void
}) {
  const [crop, setCrop] = useState({ x: 0, y: 0 })
  const [zoom, setZoom] = useState(MIN_ZOOM)
  const [area, setArea] = useState<Area | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [isSaving, setIsSaving] = useState(false)

  return (
    <Dialog
      open={source !== null}
      onOpenChange={(open) => {
        if (!open) onCancel()
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Crop your photo</DialogTitle>
          <DialogDescription>
            Drag to reposition and use the slider to zoom.
          </DialogDescription>
        </DialogHeader>

        {source ? (
          <div className="relative aspect-square w-full overflow-hidden rounded-xl bg-muted">
            <Cropper
              image={source.url}
              crop={crop}
              zoom={zoom}
              minZoom={MIN_ZOOM}
              maxZoom={MAX_ZOOM}
              aspect={1}
              cropShape="round"
              showGrid={false}
              onCropChange={setCrop}
              onZoomChange={setZoom}
              onCropComplete={(_, pixels) => setArea(pixels)}
              onMediaLoaded={() => setError(null)}
            />
          </div>
        ) : null}

        <div className="flex items-center gap-3">
          <ZoomOutIcon aria-hidden className="size-4 text-muted-foreground" />
          <Slider
            aria-label="Zoom"
            min={MIN_ZOOM}
            max={MAX_ZOOM}
            step={0.01}
            value={[zoom]}
            onValueChange={(value) =>
              setZoom(Array.isArray(value) ? (value[0] ?? MIN_ZOOM) : value)
            }
          />
          <ZoomInIcon aria-hidden className="size-4 text-muted-foreground" />
        </div>

        {error ? (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        ) : null}

        <DialogFooter>
          <Button type="button" variant="ghost" onClick={onCancel}>
            Cancel
          </Button>
          <Button
            type="button"
            disabled={!source || !area || isSaving}
            onClick={async () => {
              if (!source || !area) return
              setIsSaving(true)
              try {
                onCropped(await cropToFile(source, area))
              } catch {
                setError("This image could not be read. Try another file.")
              } finally {
                setIsSaving(false)
              }
            }}
          >
            {isSaving ? "Preparing..." : "Save photo"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

async function cropToFile(
  source: { url: string; name: string },
  area: Area
): Promise<File> {
  const image = new Image()
  image.src = source.url
  await image.decode()

  const size = Math.min(OUTPUT_SIZE, Math.round(area.width))
  const canvas = document.createElement("canvas")
  canvas.width = size
  canvas.height = size

  const context = canvas.getContext("2d")
  if (!context) throw new Error("Canvas is not available.")

  // JPEG has no transparency: show transparent areas as white, as the API does...
  context.fillStyle = "#fff"
  context.fillRect(0, 0, size, size)
  context.imageSmoothingQuality = "high"
  context.drawImage(
    image,
    area.x,
    area.y,
    area.width,
    area.height,
    0,
    0,
    size,
    size
  )

  const blob = await new Promise<Blob | null>((resolve) =>
    canvas.toBlob(resolve, "image/jpeg", 0.92)
  )
  if (!blob) throw new Error("The crop could not be encoded.")

  const name = source.name.replace(/\.[^.]+$/, "") || "avatar"
  return new File([blob], `${name}.jpg`, { type: "image/jpeg" })
}
