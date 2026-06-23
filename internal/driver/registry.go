package driver

import "fmt"

// registry of known drivers — DHO must be checked before DS1000Z (DHO IDN also
// contains "DS" on some firmware; DHO match is more specific).
var registry = []ScopeDriver{
	&DHODriver{},
	&DS1000ZDriver{},
}

// AllTwoSourceItems is the union of every family's two-source items.
// Used to reject two-source items passed to the single-source measure().
var AllTwoSourceItems = func() map[string]struct{} {
	all := make(map[string]struct{})
	for _, d := range registry {
		for k := range d.TwoSourceItems() {
			all[k] = struct{}{}
		}
	}
	// Include DS1000Z alias names so they are rejected from single-source too.
	for k := range dhoAliases {
		all[k] = struct{}{}
	}
	return all
}()

// DriverFor selects the dialect driver from a scope's *IDN? string.
// Returns an error if no registered driver recognises the identity.
func DriverFor(idn string) (ScopeDriver, error) {
	for _, d := range registry {
		if d.Matches(idn) {
			return d, nil
		}
	}
	names := make([]string, len(registry))
	for i, d := range registry {
		names[i] = d.Name()
	}
	return nil, fmt.Errorf("unsupported instrument: %q — no driver matched (supported: %v)", idn, names)
}
