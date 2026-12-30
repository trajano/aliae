//go:build !windows

package commandcache

import "os/exec"

// ColdLookup resolves commands during one config load.
type ColdLookup struct{}

// LookPath resolves name using the standard Unix lookup.
func (*ColdLookup) LookPath(name string) (string, error) {
	return exec.LookPath(name)
}
