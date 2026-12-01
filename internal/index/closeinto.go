package index

import (
	"errors"
	"io"
)

// closeInto closes c and joins any close error into *err.
// It is meant to be deferred with a named error return value.
func closeInto(err *error, c io.Closer) {
	*err = errors.Join(*err, c.Close())
}
