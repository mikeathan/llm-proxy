package places

import (
	"encoding/binary"
	"errors"
	"strings"
)

// A map tile is a protocol buffer (Mapbox Vector Tile 2.1). Only its "poi" layer is read, and only what a place needs: its id, its class, its names and
// where it is. The bytes come from another server, so every length is checked and nothing is allocated from a number the tile states.

// poi is one point of interest as the map has it.
type poi struct {
	ID              uint64
	Class, Subclass string
	Name            string
	// English is the English name where the map has one that differs.
	English string
	// Languages is how many languages the name is written in: the more, the better known the place.
	Languages int
	At        Point
}

var errBadTile = errors.New("the map tile could not be read")

const (
	poiLayer      = "poi"
	defaultExtent = 4096
	// maxTilePOIs bounds one tile; the fullest city tile seen has under 5000.
	maxTilePOIs = 20000
	maxNameLen  = 120
)

// Field numbers of the tile format.
const (
	tileLayers                                                  = 3
	layerName, layerFeatures, layerKeys, layerVals, layerExtent = 1, 2, 3, 4, 5
	featureID, featureTags, featureType, featureGeometry        = 1, 2, 3, 4
	valueString                                                 = 1
	geometryPoint                                               = 1
)

// fields walks a message. It calls visit with each field's number and its bytes (a varint is given as num) and stops at the first error.
func fields(b []byte, visit func(field int, num uint64, data []byte) error) error {
	for len(b) > 0 {
		key, n := binary.Uvarint(b)
		if n <= 0 {
			return errBadTile
		}
		b = b[n:]
		var num uint64
		var data []byte
		switch key & 7 {
		case 0:
			if num, n = binary.Uvarint(b); n <= 0 {
				return errBadTile
			}
			b = b[n:]
		case 1, 5:
			size := map[uint64]int{1: 8, 5: 4}[key&7]
			if len(b) < size {
				return errBadTile
			}
			b = b[size:]
		case 2:
			size, n := binary.Uvarint(b)
			if n <= 0 || size > uint64(len(b)-n) {
				return errBadTile
			}
			data, b = b[n:n+int(size)], b[n+int(size):]
		default:
			return errBadTile
		}
		if err := visit(int(key>>3), num, data); err != nil {
			return err
		}
	}
	return nil
}

// layer is the poi layer before its features are read: the names and values its features point into.
type layer struct {
	name     string
	extent   uint64
	keys     []string
	values   []string
	features [][]byte
}

func readLayer(b []byte) (layer, error) {
	l := layer{extent: defaultExtent}
	err := fields(b, func(field int, num uint64, data []byte) error {
		switch field {
		case layerName:
			l.name = string(data)
		case layerFeatures:
			l.features = append(l.features, data)
		case layerKeys:
			l.keys = append(l.keys, string(data))
		case layerVals:
			text := ""
			if err := fields(data, func(f int, _ uint64, d []byte) error {
				if f == valueString {
					text = string(d)
				}
				return nil
			}); err != nil {
				return err
			}
			l.values = append(l.values, text)
		case layerExtent:
			l.extent = num
		}
		return nil
	})
	if l.extent == 0 {
		return l, errBadTile
	}
	return l, err
}

// readPOIs gives the points of interest that keep wants, of those inside the tile: a tile also carries a rim of its neighbours'.
func readPOIs(b []byte, t tile, keep func(poi) bool) ([]poi, error) {
	var out []poi
	err := fields(b, func(field int, _ uint64, data []byte) error {
		if field != tileLayers {
			return nil
		}
		l, err := readLayer(data)
		if err != nil || l.name != poiLayer {
			return err
		}
		if len(l.features) > maxTilePOIs {
			return errBadTile
		}
		for _, f := range l.features {
			p, ok, err := l.read(f, t)
			if err != nil {
				return err
			}
			if ok && keep(p) {
				out = append(out, p)
			}
		}
		return nil
	})
	return out, err
}

// read decodes one feature. ok is false for one that is no point or lies outside the tile.
func (l layer) read(b []byte, t tile) (p poi, ok bool, err error) {
	var tags, geometry []byte
	kind := uint64(0)
	err = fields(b, func(field int, num uint64, data []byte) error {
		switch field {
		case featureID:
			p.ID = num
		case featureTags:
			tags = data
		case featureType:
			kind = num
		case featureGeometry:
			geometry = data
		}
		return nil
	})
	if err != nil || kind != geometryPoint {
		return p, false, err
	}
	if err := l.tags(tags, &p); err != nil {
		return p, false, err
	}
	x, y, err := firstPoint(geometry)
	if err != nil {
		return p, false, err
	}
	if !l.inside(x) || !l.inside(y) {
		return p, false, nil
	}
	size := float64(l.extent)
	p.At = t.at(float64(x)/size, float64(y)/size)
	return p, true, nil
}

// inside says whether a place on one axis belongs to this tile and not to its neighbour, whose edge a tile repeats.
func (l layer) inside(v int64) bool { return v >= 0 && v < int64(l.extent) }

func (l layer) tags(b []byte, p *poi) error {
	for len(b) > 0 {
		k, n := binary.Uvarint(b)
		if n <= 0 {
			return errBadTile
		}
		v, m := binary.Uvarint(b[n:])
		if m <= 0 || k >= uint64(len(l.keys)) || v >= uint64(len(l.values)) {
			return errBadTile
		}
		b = b[n+m:]
		p.set(l.keys[k], l.values[v])
	}
	return nil
}

func (p *poi) set(key, value string) {
	switch key {
	case "class":
		p.Class = value
	case "subclass":
		p.Subclass = value
	case "name":
		p.Name = oneLine(value, maxNameLen)
	case "name:en":
		p.English = oneLine(value, maxNameLen)
	}
	if strings.HasPrefix(key, "name:") && !strings.HasPrefix(key, "name:latin") && !strings.HasPrefix(key, "name:nonlatin") {
		p.Languages++
	}
}

// firstPoint reads the first position of a point geometry: a "move to" command, then x and y, zigzag encoded.
func firstPoint(b []byte) (x, y int64, err error) {
	command, n := binary.Uvarint(b)
	if n <= 0 || command&7 != 1 || command>>3 < 1 {
		return 0, 0, errBadTile
	}
	x, xn := binary.Varint(b[n:]) // Go's signed varint is the same zigzag
	if xn <= 0 {
		return 0, 0, errBadTile
	}
	y, yn := binary.Varint(b[n+xn:])
	if yn <= 0 {
		return 0, 0, errBadTile
	}
	return x, y, nil
}
