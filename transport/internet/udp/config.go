package udp

import (
	"github.com/xray-protect/xray-protect/common"
	"github.com/xray-protect/xray-protect/transport/internet"
)

func init() {
	common.Must(internet.RegisterProtocolConfigCreator(protocolName, func() interface{} {
		return new(Config)
	}))
}
