package places

import (
	"net/http"
	"time"
)

// mapLayer is one kind of map picture this service passes on.
type mapLayer string

const (
	// layerStreets is the vector map: streets, buildings, names and the points of interest a look around reads.
	layerStreets mapLayer = "streets"
	// layerTerrain is the height of the ground, for shaded hills and the 3D view.
	layerTerrain mapLayer = "terrain"
	// layerSatellite is a picture from above. Most of the world ends at zoom 13, where a pixel is several metres; a few countries go deeper.
	layerSatellite mapLayer = "satellite"
)

// groundPattern and photoPattern are Mapterhorn's tiles (ADR-0180): open data, no key, and its makers allow keeping them.
const (
	groundHost    = "https://tiles.mapterhorn.com"
	groundPattern = groundHost + "/{z}/{x}/{y}.webp"
	photoPattern  = groundHost + "/imagery/{z}/{x}/{y}.webp"
	pictureType   = "image/webp"
)

// layerSpec is what is fixed about a layer.
type layerSpec struct {
	// pattern is the address of its tiles; "" for the streets, whose address is looked up.
	pattern   string
	mediaType string
	// maxZoom is the deepest zoom asked for, everywhere the deepest zoom the whole world has.
	maxZoom, everywhere int
	// freshFor is how old a kept tile may be before a new one is fetched.
	freshFor time.Duration
	// keepFrom and keepTo are the zooms a saved area holds.
	keepFrom, keepTo int
	// fullBytes is the average size of a tile in the middle of a very large city, for saying the most an area may take before it is fetched (measured in London
	// on 2026-12-24, 5 km around the British Museum; a suburb takes about a third).
	fullBytes int64
}

const day = 24 * time.Hour

var layerSpecs = map[mapLayer]layerSpec{
	layerStreets:   {mediaType: tileMediaType, maxZoom: maxZoom, everywhere: maxZoom, freshFor: 30 * day, keepFrom: 0, keepTo: maxZoom, fullBytes: 320 << 10},
	layerTerrain:   {pattern: groundPattern, mediaType: pictureType, maxZoom: 12, everywhere: 12, freshFor: 365 * day, keepFrom: 5, keepTo: 12, fullBytes: 75 << 10},
	layerSatellite: {pattern: photoPattern, mediaType: pictureType, maxZoom: 17, everywhere: 13, freshFor: 365 * day, keepFrom: 5, keepTo: 13, fullBytes: 85 << 10},
}

func (l mapLayer) valid() bool { _, ok := layerSpecs[l]; return ok }

// square is one tile of one layer.
type square struct {
	Layer mapLayer
	tile
}

func (s square) valid() bool {
	spec, ok := layerSpecs[s.Layer]
	return ok && s.validTo(spec.maxZoom)
}

// accepts says whether bytes are of the media type a layer promises, so an error page is never kept or passed on as a picture.
func (l mapLayer) accepts(body []byte) bool {
	spec := layerSpecs[l]
	return spec.mediaType != pictureType || http.DetectContentType(body) == pictureType
}
