package conf

import (
	"strings"

	"github.com/xray-protect/xray-protect/app/commander"
	loggerservice "github.com/xray-protect/xray-protect/app/log/command"
	observatoryservice "github.com/xray-protect/xray-protect/app/observatory/command"
	handlerservice "github.com/xray-protect/xray-protect/app/proxyman/command"
	routerservice "github.com/xray-protect/xray-protect/app/router/command"
	statsservice "github.com/xray-protect/xray-protect/app/stats/command"
	"github.com/xray-protect/xray-protect/common/errors"
	"github.com/xray-protect/xray-protect/common/serial"
)

type APIConfig struct {
	Tag      string   `json:"tag"`
	Listen   string   `json:"listen"`
	Services []string `json:"services"`
}

func (c *APIConfig) Build() (*commander.Config, error) {
	if c.Tag == "" {
		return nil, errors.New("API tag can't be empty.")
	}

	services := make([]*serial.TypedMessage, 0, 16)
	for _, s := range c.Services {
		switch strings.ToLower(s) {
		case "reflectionservice":
			services = append(services, serial.ToTypedMessage(&commander.ReflectionConfig{}))
		case "handlerservice":
			services = append(services, serial.ToTypedMessage(&handlerservice.Config{}))
		case "loggerservice":
			services = append(services, serial.ToTypedMessage(&loggerservice.Config{}))
		case "statsservice":
			services = append(services, serial.ToTypedMessage(&statsservice.Config{}))
		case "observatoryservice":
			services = append(services, serial.ToTypedMessage(&observatoryservice.Config{}))
		case "routingservice":
			services = append(services, serial.ToTypedMessage(&routerservice.Config{}))
		}
	}

	return &commander.Config{
		Tag:     c.Tag,
		Listen:  c.Listen,
		Service: services,
	}, nil
}
