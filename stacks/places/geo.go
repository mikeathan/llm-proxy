package places

import (
	"errors"
	"math"
)

// Point is a position on Earth, in degrees.
type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

const (
	earthMeters = 6371008.8
	// maxTileLat is where the web map's square ends; there are no tiles beyond it.
	maxTileLat = 85.0511
)

var errNotAPlace = errors.New("that is not a point on the map")

// check refuses what is not a position: out of range, not a number, or the 0,0 a form sends when it has none.
func (p Point) check() error {
	ok := math.Abs(p.Lat) <= maxTileLat && math.Abs(p.Lon) <= 180 // a NaN fails both
	if !ok || (p.Lat == 0 && p.Lon == 0) {
		return errNotAPlace
	}
	return nil
}

// coarse is the point as another server may see it: about 100 m, which is enough to put nearby answers first.
func (p Point) coarse() Point {
	return Point{Lat: math.Round(p.Lat*1000) / 1000, Lon: math.Round(p.Lon*1000) / 1000}
}

func radians(deg float64) float64 { return deg * math.Pi / 180 }

// metersTo is the distance over the ground.
func (p Point) metersTo(q Point) float64 {
	dLat, dLon := radians(q.Lat-p.Lat), radians(q.Lon-p.Lon)
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(radians(p.Lat))*math.Cos(radians(q.Lat))*math.Pow(math.Sin(dLon/2), 2)
	return 2 * earthMeters * math.Asin(math.Min(1, math.Sqrt(h)))
}

var compass = [8]string{"north", "north-east", "east", "south-east", "south", "south-west", "west", "north-west"}

// directionTo is the way to q in words.
func (p Point) directionTo(q Point) string {
	dLon := radians(q.Lon - p.Lon)
	y := math.Sin(dLon) * math.Cos(radians(q.Lat))
	x := math.Cos(radians(p.Lat))*math.Sin(radians(q.Lat)) - math.Sin(radians(p.Lat))*math.Cos(radians(q.Lat))*math.Cos(dLon)
	deg := math.Mod(math.Atan2(y, x)*180/math.Pi+360, 360)
	return compass[int(math.Round(deg/45))%8]
}

// box is the smallest rectangle that holds the circle of the given radius.
func (p Point) box(meters float64) (south, west, north, east float64) {
	dLat := meters / earthMeters * 180 / math.Pi
	dLon := dLat / math.Max(math.Cos(radians(p.Lat)), 0.05)
	return p.Lat - dLat, p.Lon - dLon, p.Lat + dLat, p.Lon + dLon
}

// tile names one square of the web map.
type tile struct{ Z, X, Y int }

// validTo says whether the tile exists on a map that ends at the given zoom.
func (t tile) validTo(deepest int) bool {
	return t.Z >= 0 && t.Z <= deepest && t.X >= 0 && t.Y >= 0 && t.X < 1<<t.Z && t.Y < 1<<t.Z
}

// position is where p falls on the map at zoom z, in tiles.
func (p Point) position(z int) (x, y float64) {
	n := float64(int(1) << z)
	return (p.Lon + 180) / 360 * n, (1 - math.Asinh(math.Tan(radians(p.Lat)))/math.Pi) / 2 * n
}

// at is the point fx, fy (0 to 1) into the tile.
func (t tile) at(fx, fy float64) Point {
	n := float64(int(1) << t.Z)
	lat := math.Atan(math.Sinh(math.Pi * (1 - 2*(float64(t.Y)+fy)/n)))
	return Point{Lat: lat * 180 / math.Pi, Lon: (float64(t.X)+fx)/n*360 - 180}
}

// tilesAround are the squares at zoom z that the circle touches. East and west of the date line are one map, so x wraps.
func tilesAround(p Point, meters float64, z int) []tile {
	south, west, north, east := p.box(meters)
	x0, y0 := Point{Lat: math.Min(north, maxTileLat), Lon: west}.position(z)
	x1, y1 := Point{Lat: math.Max(south, -maxTileLat), Lon: east}.position(z)
	n := 1 << z
	var out []tile
	for y := max(int(math.Floor(y0)), 0); y <= min(int(math.Floor(y1)), n-1); y++ {
		for x := int(math.Floor(x0)); x <= int(math.Floor(x1)); x++ {
			t := tile{Z: z, X: ((x % n) + n) % n, Y: y}
			if t.nearestTo(p, x).metersTo(p) <= meters {
				out = append(out, t)
			}
		}
	}
	return out
}

// nearestTo is the point of the tile closest to p; column is the tile's x before it was wrapped.
func (t tile) nearestTo(p Point, column int) Point {
	px, py := p.position(t.Z)
	return t.at(min(max(px-float64(column), 0), 1), min(max(py-float64(t.Y), 0), 1))
}
