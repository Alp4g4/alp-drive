package system

import (
	"time"

	"github.com/Alp4g4/alp-drive/internal/application/ports/clock"
)

var _ clock.Clock = Clock{}

type Clock struct{}

func NewClock() Clock {
	return Clock{}
}

func (Clock) Now() time.Time {
	return time.Now().UTC()
}
