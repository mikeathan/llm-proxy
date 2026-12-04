package sources

import "fmt"

// Show is one named way to read a raw number: the unit it is shown in and what each raw value is divided by. The owner picks one by name
// (a card's "Show as"); nobody types a divisor. It is stored as the field's Unit and Divide, the one place a conversion lives (ADR-0108).
type Show struct {
	ID     string
	Label  string
	Unit   string
	Divide float64
}

// AsIs is the choice that takes a conversion away.
const AsIs = "as-is"

// Shows lists the conversions, in the order a menu offers them. Jellyfin counts a runtime in ticks of 100 nanoseconds.
var Shows = []Show{
	{ID: AsIs, Label: "As it is"},
	{ID: "min-from-ticks", Label: "Minutes (from ticks)", Unit: "min", Divide: 600000000},
	{ID: "min-from-s", Label: "Minutes (from seconds)", Unit: "min", Divide: 60},
	{ID: "h-from-s", Label: "Hours (from seconds)", Unit: "h", Divide: 3600},
	{ID: "s-from-ms", Label: "Seconds (from milliseconds)", Unit: "s", Divide: 1000},
	{ID: "mb-from-bytes", Label: "MB (from bytes)", Unit: "MB", Divide: 1e6},
	{ID: "gb-from-bytes", Label: "GB (from bytes)", Unit: "GB", Divide: 1e9},
}

// ShowByID finds a conversion by its name.
func ShowByID(id string) (Show, bool) {
	for _, s := range Shows {
		if s.ID == id {
			return s, true
		}
	}
	return Show{}, false
}

// ShowOf names the conversion a field has now: a named one when its unit and divisor match, "custom" for any other divisor, AsIs for none.
func ShowOf(f Field) string {
	if f.Divide <= 0 {
		return AsIs
	}
	for _, s := range Shows {
		if s.Divide == f.Divide && s.Unit == f.Unit {
			return s.ID
		}
	}
	return "custom"
}

// WithShow returns the sources with one field of one read set to a named conversion; AsIs clears the unit and the divisor. The list given is
// not changed.
func WithShow(list []Source, source, read, field, show string) ([]Source, error) {
	sh, ok := ShowByID(show)
	if !ok {
		return nil, invalid("%q is not a way to show a number", cutText(show, 40))
	}
	out := make([]Source, len(list))
	copy(out, list)
	for i := range out {
		if out[i].Name != source {
			continue
		}
		reads := make([]Read, len(out[i].Reads))
		copy(reads, out[i].Reads)
		for j := range reads {
			if reads[j].Name != read {
				continue
			}
			fields := make([]Field, len(reads[j].Fields))
			copy(fields, reads[j].Fields)
			for k := range fields {
				if fields[k].Label == field {
					fields[k].Unit, fields[k].Divide = sh.Unit, sh.Divide
					reads[j].Fields = fields
					out[i].Reads = reads
					return out, nil
				}
			}
			return nil, fmt.Errorf("%w: the read %q has no value %q", ErrInvalid, read, cutText(field, 40))
		}
		return nil, fmt.Errorf("%w: the source %q has no read %q", ErrInvalid, source, cutText(read, 40))
	}
	return nil, fmt.Errorf("%w: no source named %q", ErrInvalid, cutText(source, 40))
}
