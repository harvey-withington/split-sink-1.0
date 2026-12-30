package control

import (
	"context"
	"fmt"
	"net"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// pipeName is the pipe of the app with this instance ID.
func pipeName(id string) string { return `\\.\pipe\` + id + "-control" }

// Listen opens the pipe. Only this Windows user can use it, and only from this
// PC. It fails if there is one with that name already.
func Listen(id string) (net.Listener, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(pipeName(id), &winio.PipeConfig{
		SecurityDescriptor: fmt.Sprintf("D:P(A;;GA;;;%s)", user.User.Sid),
	})
}

func dial(ctx context.Context, id string) (net.Conn, error) {
	return winio.DialPipeContext(ctx, pipeName(id))
}
