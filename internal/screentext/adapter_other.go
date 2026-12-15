//go:build !windows

package screentext

import (
	"context"
	"image"
)

type noAdapter struct{}

// NewAdapter is the system's adapter; this system has none yet, and says so.
func NewAdapter() Adapter { return noAdapter{} }

func (noAdapter) WordAt(context.Context, image.Point) (Word, error) { return Word{}, ErrUnsupported }
func (noAdapter) Keys() Keys                                        { return Keys{} }
func (noAdapter) Pointer() image.Point                              { return image.Point{} }
func (noAdapter) Supported() bool                                   { return false }
func (noAdapter) Close()                                            {}
