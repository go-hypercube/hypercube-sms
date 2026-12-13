// Command standalone records one completed SMS by default. Pass -send and supply
// SMS_* configuration plus SMS_TO to make one explicit live submission.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/go-hypercube/go-hypercube/config"
	sms "github.com/go-hypercube/hypercube-sms"
	"github.com/go-hypercube/hypercube-sms/smstest"
)

// main owns process cancellation and reports failures without private data.
func main() {
	send := flag.Bool("send", false, "submit once through Twilio instead of recording")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *send); err != nil {
		// Do not print configuration, destinations, content, or arbitrary errors.
		slog.Error("SMS example failed")
		os.Exit(1)
	}
}

// run uses an independent service and enables network submission only explicitly.
func run(ctx context.Context, send bool) error {
	options := sms.Options{Transport: smstest.NewRecorder(), From: "Hypercube"}
	to := "+15550000002"
	if send {
		cfg, err := config.NewEnvConfig("")
		if err != nil {
			return err
		}
		options, err = sms.OptionsFromConfig(cfg)
		if err != nil {
			return err
		}
		if err := config.Require(cfg, "SMS_TO"); err != nil {
			return err
		}
		to = cfg.ReadString("SMS_TO")
	}
	service, err := sms.NewService(options)
	if err != nil {
		return err
	}
	if err := service.Send(ctx, sms.Message{To: to, Body: "Your report is ready."}); err != nil {
		return err
	}
	fmt.Println("SMS submission acknowledged.")
	return nil
}
