package peers

import "github.com/dspv/caprock/internal/remote"

// Show shows a code the test chose: a fixed nameplate, so another desk can
// stand where a relay that knows it would.
func (d *CodeDesk) Show(c remote.JoinCode) (CodeState, error) { return d.show(c, false) }
