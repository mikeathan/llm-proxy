package places

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"llm-proxy-stacks/sdk"
)

// StorageFile holds the owner's start point and saved places. They are kept because the owner pressed a button that says so; a position the browser gave is
// never written here (hereNow).
const StorageFile = "places.json"

const (
	fileVersion = 1
	maxPins     = 200
	maxPinName  = 80
	maxPinNote  = 500
	maxPinGroup = 40
)

// Pin is a place the owner named.
type Pin struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Point
	// Place is the entry in OpenStreetMap the pin stands for, when it was saved from one.
	Place string `json:"place,omitempty"`
	Note  string `json:"note,omitempty"`
	Group string `json:"group,omitempty"`
	// Favourite puts it at the top of the list.
	Favourite bool `json:"favourite,omitempty"`
}

type document struct {
	Version int   `json:"version"`
	NextID  int64 `json:"next_id"`
	// Start is where a look around begins when the browser gives no position.
	Start *Pin  `json:"start,omitempty"`
	Pins  []Pin `json:"pins,omitempty"`
	// Quick is the row of quick searches the owner chose; nil while they chose none.
	Quick []Quick `json:"quick,omitempty"`
}

// store keeps the document in the stack's data folder. Each change is saved before it returns.
type store struct {
	mu  sync.Mutex
	dir stacksdk.DataDir
	doc document
}

// openStore reads the file, or starts empty when there is none. A file that cannot be understood is set aside, so one bad write does not stop the module.
func openStore(dir stacksdk.DataDir) (*store, error) {
	st := &store{dir: dir, doc: document{Version: fileVersion, NextID: 1}}
	raw, err := dir.Read(StorageFile)
	if errors.Is(err, stacksdk.Errorf(stacksdk.CodeNotFound, "")) {
		return st, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read the saved places: %w", err)
	}
	var doc document
	if json.Unmarshal(raw, &doc) != nil || doc.Version != fileVersion || doc.NextID < 1 {
		if err := dir.Quarantine(StorageFile); err != nil {
			return nil, fmt.Errorf("failed to set the unreadable places file aside: %w", err)
		}
		return st, nil
	}
	st.doc = doc
	return st, nil
}

func (st *store) read() document {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.doc.copied()
}

func (d document) copied() document {
	d.Pins, d.Quick = slices.Clone(d.Pins), slices.Clone(d.Quick)
	if d.Start != nil {
		start := *d.Start
		d.Start = &start
	}
	return d
}

// change applies fn to a copy and keeps it only once it is on disk.
func (st *store) change(fn func(*document) error) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	next := st.doc.copied()
	if err := fn(&next); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(next, "", " ")
	if err != nil {
		return fmt.Errorf("failed to encode the saved places: %w", err)
	}
	if err := st.dir.Write(StorageFile, raw); err != nil {
		return fmt.Errorf("failed to save the places: %w", err)
	}
	st.doc = next
	return nil
}

func (st *store) setStart(p *Pin) error {
	return st.change(func(d *document) error { d.Start = p; return nil })
}

func (st *store) addPin(p Pin) (Pin, error) {
	err := st.change(func(d *document) error {
		if len(d.Pins) >= maxPins {
			return stacksdk.Errorf(stacksdk.CodeInvalid, fmt.Sprintf("there are already %d saved places; remove one first", maxPins))
		}
		p.ID = d.NextID
		d.NextID++
		d.Pins = append(d.Pins, p)
		return nil
	})
	return p, err
}

// changePin replaces what the owner wrote about a saved place; where it is stays.
func (st *store) changePin(id int64, p Pin) (saved Pin, err error) {
	err = st.change(func(d *document) error {
		at := slices.IndexFunc(d.Pins, func(q Pin) bool { return q.ID == id })
		if at < 0 {
			return stacksdk.Errorf(stacksdk.CodeNotFound, "that place is no longer saved")
		}
		q := &d.Pins[at]
		q.Name, q.Note, q.Group, q.Favourite = firstOf(p.Name, q.Name), p.Note, p.Group, p.Favourite
		saved = *q
		return nil
	})
	return saved, err
}

func (st *store) removePin(id int64) error {
	return st.change(func(d *document) error {
		at := slices.IndexFunc(d.Pins, func(p Pin) bool { return p.ID == id })
		if at < 0 {
			return stacksdk.Errorf(stacksdk.CodeNotFound, "that place is no longer saved")
		}
		d.Pins = slices.Delete(d.Pins, at, at+1)
		return nil
	})
}

// named is the start point or saved place the owner called name.
func (d document) named(name string) (Pin, bool) {
	list := d.Pins
	if d.Start != nil {
		list = append([]Pin{*d.Start}, list...)
	}
	at := slices.IndexFunc(list, func(p Pin) bool { return strings.EqualFold(p.Name, strings.TrimSpace(name)) })
	if at < 0 {
		return Pin{}, false
	}
	return list[at], true
}
