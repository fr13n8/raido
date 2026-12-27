package tunnel

import (
	"errors"
	"net/netip"
)

// Preserve successful operations even if another route in the batch fails.
// An interface address and its network name the same kernel route.
type routes map[string]struct{}

func (r routes) update(add bool, apply func(...string) error, values ...string) error {
	var errs []error
	for _, value := range values {
		p, err := netip.ParsePrefix(value)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		key := p.Masked().String()
		if err := apply(key); err != nil {
			errs = append(errs, err)
			continue
		}
		if add {
			r[key] = struct{}{}
		} else {
			delete(r, key)
		}
	}
	return errors.Join(errs...)
}
