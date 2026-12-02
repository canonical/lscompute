// Package gpu holds properties common to GPUs of all vendors.
//
// Vendor packages embed Properties in their own GPU property structs, so the
// generic fields are promoted and can be read directly, e.g. props.Vram.
package gpu

// Properties are vendor-agnostic GPU properties.
type Properties struct {
	// Vram is the total video memory in bytes, or nil if unknown.
	Vram *uint64
}

// GPU returns the generic GPU properties. Because vendor structs embed
// Properties, this method is promoted to them and satisfies Provider.
func (p *Properties) GPU() *Properties {
	return p
}

// Provider is implemented by every vendor-specific GPU property struct. It
// allows reading generic GPU properties without switching on the vendor.
type Provider interface {
	GPU() *Properties
}
