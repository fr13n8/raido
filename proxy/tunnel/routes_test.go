package tunnel

import (
	"errors"
	"testing"
)

func TestRouteUpdates(t *testing.T) {
	r := make(routes)
	apply := func(values ...string) error {
		if values[0] == "192.0.2.0/24" {
			return errors.New("test error")
		}
		return nil
	}
	if err := r.update(true, apply, "10.0.0.2/24", "10.0.0.3/24", "10.1.0.2/24", "192.0.2.1/24", "2001:db8::1/64"); err == nil || len(r) != 3 {
		t.Fatal(r, err)
	}
	if err := r.update(false, apply, "10.0.0.0/24", "10.1.0.2/24"); err != nil || len(r) != 1 {
		t.Fatal(r, err)
	}
	if _, ok := r["2001:db8::/64"]; !ok {
		t.Fatal(r)
	}
}
