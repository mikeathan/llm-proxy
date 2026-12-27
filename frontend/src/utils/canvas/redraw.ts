/** An image from an address, no larger than `side` either way (0: as it is), as a file drawn anew from its points: whatever else its address held is gone. */
export async function redraw(url: string, side: number, type: 'image/png' | 'image/jpeg', quality?: number): Promise<Blob | null> {
  const img = new Image()
  img.src = url
  await img.decode()
  const scale = side > 0 ? Math.min(1, side / Math.max(img.naturalWidth, img.naturalHeight)) : 1
  const canvas = document.createElement('canvas')
  canvas.width = Math.max(1, Math.round(img.naturalWidth * scale))
  canvas.height = Math.max(1, Math.round(img.naturalHeight * scale))
  const ctx = canvas.getContext('2d')
  if (!ctx) return null
  ctx.imageSmoothingQuality = 'high'
  ctx.drawImage(img, 0, 0, canvas.width, canvas.height)
  return new Promise((done) => canvas.toBlob(done, type, quality))
}
