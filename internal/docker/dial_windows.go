//go:build windows

package docker

import (
	"context"
	"net"
	"strings"
	"time"

	"github.com/Microsoft/go-winio"
)

func dialNpipe(ctx context.Context, endpoint string) (net.Conn, error) {
	pipePath := strings.TrimPrefix(endpoint, "npipe://")
	pipePath = strings.ReplaceAll(pipePath, "/", `\`)
	timeout := 5 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		if d := time.Until(deadline); d > 0 && d < timeout {
			timeout = d
		}
	}
	return winio.DialPipe(pipePath, &timeout)
}
