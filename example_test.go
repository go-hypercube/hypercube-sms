package sms_test

import (
	"context"
	"fmt"

	sms "github.com/go-hypercube/hypercube-sms"
	"github.com/go-hypercube/hypercube-sms/smstest"
)

// ExampleService_Send demonstrates delivery without an application or real provider.
func ExampleService_Send() {
	recorder := smstest.NewRecorder()
	service, err := sms.NewService(sms.Options{From: "Hypercube", Transport: recorder})
	if err != nil {
		panic(err)
	}
	if err := service.Send(context.Background(), sms.Message{To: "+15550000002", Body: "Your report is ready."}); err != nil {
		panic(err)
	}
	fmt.Println("Recorded messages:", len(recorder.Messages()))
	// Output: Recorded messages: 1
}
