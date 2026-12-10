package tagged

import (
	"context"

	"github.com/xray-protect/xray-protect/common/net"
	"github.com/xray-protect/xray-protect/features/routing"
)

type DialFunc func(ctx context.Context, dispatcher routing.Dispatcher, dest net.Destination, tag string) (net.Conn, error)

var Dialer DialFunc
