// Package graph lays out a commit graph in lanes, one row per commit, from
// each commit's parent hashes. It does not parse `git log --graph` output.
//
// Commits must arrive children first (git log --topo-order or --date-order).
// A Builder keeps the open lanes between calls, so history can be fed one
// page at a time and earlier rows never change.
package graph

import "strings"

// Commit is the part of a commit the layout needs.
type Commit struct {
	Hash    string
	Parents []string // first parent first, as git lists them
}

// Connection bits of one cell. A lane cell can connect up, down, left and
// right; a gap cell between two lanes only carries a horizontal line.
const (
	up uint8 = 1 << iota
	down
	left
	right
	node
)

// Row is one commit's line of the graph. Cells alternate lane and gap:
// Cells[2*i] is lane i and Cells[2*i+1] is the gap right of it.
type Row struct {
	Col   int     // lane of the commit itself
	Cells []uint8 // connection bits per cell
}

// Lanes returns how many lanes the row spans.
func (r Row) Lanes() int { return (len(r.Cells) + 1) / 2 }

// Builder assigns lanes. The zero value is ready to use.
type Builder struct {
	// lanes[i] is the hash lane i is waiting for, or "" when it is free.
	lanes []string
}

// Width returns the number of lanes open after the last commit.
func (b *Builder) Width() int { return len(b.lanes) }

// Next places c and returns its row.
func (b *Builder) Next(c Commit) Row {
	before := append([]string(nil), b.lanes...)

	// The commit takes the leftmost lane waiting for it. Other lanes waiting
	// for it are children's lines that end here.
	col := -1
	var ending []int
	for i, h := range b.lanes {
		if h != c.Hash {
			continue
		}
		if col < 0 {
			col = i
		} else {
			ending = append(ending, i)
		}
	}
	if col < 0 { // a branch tip: nothing above waits for it
		col = b.free(before)
	}
	for _, i := range ending {
		b.lanes[i] = ""
	}

	// The first parent continues straight down. Each other parent joins a lane
	// that already waits for it, or opens a new one.
	var targets []int
	b.lanes[col] = ""
	seen := map[string]bool{}
	for n, p := range c.Parents {
		if seen[p] {
			continue
		}
		seen[p] = true
		if n == 0 {
			b.lanes[col] = p
			continue
		}
		j := b.find(p)
		if j < 0 {
			j = b.free(before)
			b.lanes[j] = p
		}
		targets = append(targets, j)
	}

	width := max(len(before), len(b.lanes))
	cells := make([]uint8, 2*width-1)
	for i := 0; i < width; i++ {
		if i < len(before) && before[i] != "" {
			cells[2*i] |= up
		}
		if i < len(b.lanes) && b.lanes[i] != "" {
			cells[2*i] |= down
		}
	}
	cells[2*col] = node
	for _, i := range ending {
		connect(cells, col, i)
	}
	for _, j := range targets {
		connect(cells, col, j)
	}

	for len(b.lanes) > 0 && b.lanes[len(b.lanes)-1] == "" {
		b.lanes = b.lanes[:len(b.lanes)-1]
	}
	last := len(cells) - 1
	for last > 2*col && cells[last] == 0 {
		last--
	}
	return Row{Col: col, Cells: cells[:last+1]}
}

// find returns the lane waiting for hash, or -1.
func (b *Builder) find(hash string) int {
	for i, h := range b.lanes {
		if h == hash {
			return i
		}
	}
	return -1
}

// free returns the leftmost lane that was free before this row and is still
// free, appending one when there is none. A lane that ends in this row is not
// reused in the same row, where a line into it would read as passing through.
func (b *Builder) free(before []string) int {
	for i, h := range b.lanes {
		if h == "" && (i >= len(before) || before[i] == "") {
			return i
		}
	}
	b.lanes = append(b.lanes, "")
	return len(b.lanes) - 1
}

// connect draws a horizontal line from the node in lane col to lane j.
func connect(cells []uint8, col, j int) {
	lo, hi := 2*min(col, j), 2*max(col, j)
	for k := lo + 1; k < hi; k++ {
		cells[k] |= left | right
	}
	if j > col {
		cells[hi] |= left
	} else {
		cells[lo] |= right
	}
}

// glyphs maps connection bits to box-drawing characters.
var glyphs = map[uint8]string{
	0:                        " ",
	up:                       "│",
	down:                     "│",
	up | down:                "│",
	left:                     "─",
	right:                    "─",
	left | right:             "─",
	up | left:                "┘",
	up | right:               "└",
	down | left:              "┐",
	down | right:             "┌",
	up | down | left:         "┤",
	up | down | right:        "├",
	down | left | right:      "┬",
	up | left | right:        "┴",
	up | down | left | right: "┼",
}

// Pad returns how many cells Render(maxLanes, …) draws for this row.
func (r Row) Pad(maxLanes int) int {
	if maxLanes > 0 && r.Lanes() > maxLanes {
		return 2*maxLanes - 1
	}
	return len(r.Cells)
}

// Render draws the row, one terminal column per cell, with nodeGlyph for the
// commit. maxLanes > 0 caps the lanes drawn: when the row is wider, the last
// visible lane shows the commit if it lies beyond the cap, or "…" otherwise.
func (r Row) Render(maxLanes int, nodeGlyph string) string {
	n := r.Pad(maxLanes)
	clipped := n < len(r.Cells)
	var sb strings.Builder
	for k := 0; k < n; k++ {
		switch {
		case clipped && k == n-1 && r.Col >= maxLanes-1:
			sb.WriteString(nodeGlyph)
		case clipped && k == n-1:
			sb.WriteString("…")
		case r.Cells[k]&node != 0:
			sb.WriteString(nodeGlyph)
		default:
			sb.WriteString(glyphs[r.Cells[k]])
		}
	}
	return sb.String()
}
