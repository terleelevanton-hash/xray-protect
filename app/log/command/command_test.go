package command_test

import (
	"context"
	"testing"

	"github.com/xray-protect/xray-protect/app/dispatcher"
	"github.com/xray-protect/xray-protect/app/log"
	. "github.com/xray-protect/xray-protect/app/log/command"
	"github.com/xray-protect/xray-protect/app/proxyman"
	_ "github.com/xray-protect/xray-protect/app/proxyman/inbound"
	_ "github.com/xray-protect/xray-protect/app/proxyman/outbound"
	"github.com/xray-protect/xray-protect/common"
	"github.com/xray-protect/xray-protect/common/serial"
	"github.com/xray-protect/xray-protect/core"
)

func TestLoggerRestart(t *testing.T) {
	v, err := core.New(&core.Config{
		App: []*serial.TypedMessage{
			serial.ToTypedMessage(&log.Config{}),
			serial.ToTypedMessage(&dispatcher.Config{}),
			serial.ToTypedMessage(&proxyman.InboundConfig{}),
			serial.ToTypedMessage(&proxyman.OutboundConfig{}),
		},
	})
	common.Must(err)
	common.Must(v.Start())

	server := &LoggerServer{
		V: v,
	}
	common.Must2(server.RestartLogger(context.Background(), &RestartLoggerRequest{}))
}
