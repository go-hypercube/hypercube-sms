// Package pluginexample demonstrates registering SMS with an existing host.
package pluginexample

import (
	"github.com/go-hypercube/go-hypercube/app"
	sms "github.com/go-hypercube/hypercube-sms"
)

// Install registers SMS before application setup. After setup, resolve
// *sms.Service or sms.Transport. The caller owns transport and closes it only
// after all senders have stopped.
func Install(application *app.App, transport sms.Transport) error {
	p, err := sms.New(sms.Options{Transport: transport, From: "Hypercube"})
	if err != nil {
		return err
	}
	return application.UsePlugin(p)
}
