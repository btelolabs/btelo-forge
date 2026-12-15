//go:build !windows && !darwin

package sayaloud

// NewAdapter is an adapter that cannot speak, on a system this has no voice for yet.
func NewAdapter() Adapter { return noAdapter{} }

type noAdapter struct{}

func (noAdapter) Voices() []Voice                                { return nil }
func (noAdapter) Render(string, string, float64) ([]byte, error) { return nil, ErrUnsupported }
func (noAdapter) Supported() bool                                { return false }
func (noAdapter) Close()                                         {}
