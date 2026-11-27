// The interface-size setting renders as a CSS zoom on <body>, which splits
// coordinate spaces: pointer events and getBoundingClientRect report visual
// pixels, while lengths assigned to elements inside the zoom render
// multiplied by the factor — so positioning code converts with visual / zoom.

export function uiZoom(): number {
  try {
    const raw = getComputedStyle(document.body).zoom as unknown as string
    const zoom = Number.parseFloat(raw)
    return Number.isFinite(zoom) && zoom > 0 ? zoom : 1
  } catch {
    return 1
  }
}

export function visualToLayout(px: number): number {
  return px / uiZoom()
}
