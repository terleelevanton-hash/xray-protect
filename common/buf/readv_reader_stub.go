//go:build openbsd

package buf

import (
	"io"
	"syscall"

	"github.com/xray-protect/xray-protect/features/stats"
)

func useReadV() bool {
	return false
}

func NewReadVReader(reader io.Reader, rawConn syscall.RawConn, counter stats.Counter) Reader {
	panic("not implemented")
}
