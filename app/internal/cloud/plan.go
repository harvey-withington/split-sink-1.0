package cloud

import (
	"context"
	"strings"

	"github.com/rclone/rclone/fs"

	"github.com/harvey-withington/split-sink-1.0/app/internal/conflict"
)

// action is what a sync does about one file.
type action int

const (
	nothing     action = iota
	remember           // both sides have the same: note that
	forget             // neither side has it any more
	upload             // to the cloud
	download           // to this PC
	deleteHere         // it was deleted in the cloud
	deleteThere        // it was deleted on this PC
	ask                // it changed on both sides
	keepBoth           // the user's answer to that
)

// keyOf makes names that Windows takes for the same file the same.
func keyOf(path string) string { return strings.ToLower(path) }

// changes is how the two sides of a file compare with what is remembered.
type changes struct {
	here, there               bool // it is there
	known                     bool // it is remembered
	changedHere, changedThere bool
	same                      bool // the two sides are the same as each other
}

// decide is the whole policy. A change beats a deletion, a deletion needs
// proof that the file was once the same on both sides, and two changes are for
// the user to settle.
func decide(c changes) action {
	switch {
	case !c.here && !c.there:
		return forget
	case !c.there:
		if c.known && !c.changedHere {
			return deleteHere
		}
		return upload
	case !c.here:
		if c.known && !c.changedThere {
			return deleteThere
		}
		return download
	case c.same:
		return remember
	case !c.known, c.changedHere && c.changedThere:
		return ask
	case c.changedHere:
		return upload
	case c.changedThere:
		return download
	}
	return nothing
}

// settle replaces the question with the user's answer.
func settle(do action, choice conflict.Choice) action {
	if do != ask {
		return do
	}
	switch choice {
	case conflict.Here:
		return upload
	case conflict.There:
		return download
	case conflict.Both:
		return keepBoth
	}
	return ask
}

// step is a file and what to do about it. here and there are nil if it isn't
// on that side.
type step struct {
	do          action
	path        string
	here, there fs.Object
}

// compare looks at one file. It reads the file here only if its time has
// changed and its size hasn't.
func (by comparer) compare(ctx context.Context, here, there fs.Object, known *remembered) (changes, error) {
	c := changes{here: here != nil, there: there != nil, known: known != nil}
	if known != nil && here != nil {
		var err error
		if c.changedHere, err = by.changedHere(ctx, here, known); err != nil {
			return c, err
		}
	}
	if known != nil && there != nil {
		var err error
		if c.changedThere, err = by.changedThere(ctx, there, known); err != nil {
			return c, err
		}
	}
	if here == nil || there == nil || known != nil && c.changedHere != c.changedThere {
		return c, nil
	}
	if known != nil && !c.changedHere {
		// Nothing to do, unless only the time moved: then that is worth noting.
		c.same = !sameTimeHere(here.ModTime(ctx), known.Here)
		return c, nil
	}
	var err error
	c.same, err = by.same(ctx, here, there)
	return c, err
}
