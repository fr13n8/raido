package tunnel

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/fr13n8/raido/utils/ip"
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
		if p.Addr().Is4In6() && p.Bits() >= 96 {
			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}
		p = p.Masked()
		if ip.LoopbackRoute.Network.Contains(p.Addr().AsSlice()) {
			errs = append(errs, fmt.Errorf("%s is reserved for tunnel loopback", p))
			continue
		}
		key := p.String()
		if _, owned := r[key]; !add && !owned {
			continue
		}
		// A stopped tunnel records the edit for the next start.
		if apply != nil {
			if err := apply(key); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		if add {
			r[key] = struct{}{}
		} else {
			delete(r, key)
		}
	}
	return errors.Join(errs...)
}
