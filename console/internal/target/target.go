// Package target says what kind of node this is (docs/x86.md): the file its build put in the image. The console goes by
// the hardware named there, and never by which kind it is.
package target

import (
	"encoding/json"
	"os"
	"slices"
)

const Path = "/usr/share/patai/target.json"

// Hardware not every kind of node has.
const (
	PowerModes = "power-mode" // the owner can choose one
	PowerOff   = "power-off"  // it stays off when it's shut down; without this it halts, and its watchdog starts it again
)

type Target struct {
	Name       string   `json:"name"`
	Compatible string   `json:"compatible"`
	Hardware   []string `json:"hardware"`
}

// Read gives what the file says, or a node with no hardware of its own if it can't be read.
func Read(path string) Target {
	var t Target
	if data, err := os.ReadFile(path); err != nil || json.Unmarshal(data, &t) != nil {
		return Target{Hardware: []string{}}
	}
	if t.Hardware == nil {
		t.Hardware = []string{}
	}
	return t
}

func (t Target) Has(hardware string) bool { return slices.Contains(t.Hardware, hardware) }
