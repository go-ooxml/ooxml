package ooxml

import (
	"errors"
	"fmt"
)

// DefaultMaxCells is how many table cells a workbook may come to, over all its
// sheets, when [Options.MaxCells] says nothing.
//
// A sheet becomes a rectangle: every row is padded to the widest one. The row
// and column ceilings bound the two sides and not the area, so one cell at XFD1
// followed by empty <row/> elements asked for rows × 16 384 cells: a 1 402 byte
// workbook of 2 000 rows allocated 9.4 GB.
const DefaultMaxCells = 1 << 22

// whatCells is [LimitError.What] for the cell budget.
const whatCells = "table cells in the workbook"

// ErrTooLarge is matched by [errors.Is] for every [LimitError].
var ErrTooLarge = errors.New("ooxml: document too large")

// LimitError says which ceiling a file asked to pass.
type LimitError struct {
	What  string // what is being counted
	Limit int    // how many are allowed
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("ooxml: more than %d %s", e.Limit, e.What)
}

// Is makes every LimitError an [ErrTooLarge].
func (e *LimitError) Is(target error) bool { return target == ErrTooLarge }

// Options adjusts a parse. The zero value is what [ParseWorkbook] uses.
type Options struct {
	// MaxCells bounds the cells of all sheets together, padding included.
	// Zero or less means [DefaultMaxCells].
	MaxCells int
}

func (o Options) maxCells() int {
	if o.MaxCells > 0 {
		return o.MaxCells
	}
	return DefaultMaxCells
}
