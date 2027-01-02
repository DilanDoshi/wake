//go:build !unix

package daemon

import (
	"context"
	"errors"

	"github.com/DilanDoshi/wake/internal/core"
)

// Start refuses where there is no pty to run claude under; a cloud session started
// elsewhere is attached instead.
func (c *claudeCloud) Start(context.Context, string, core.CloudStartConfig) (core.CloudStart, error) {
	return core.CloudStart{}, errors.New("starting a cloud session needs a terminal this platform cannot give: start it in the Claude app and attach it with /new <name> --cloud <link>")
}
