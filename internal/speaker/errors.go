package speaker

import "errors"

// ErrNoSound means there is no working sound device.
var ErrNoSound = errors.New("no sound device")
