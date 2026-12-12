package blackboard_test

import (
	"errors"
	"fmt"
	"time"

	"github.com/theunrepentantgeek/blackboard"
)

func ExampleBlackboard_Subscribe() {
	type Clue struct{ Description string }

	investigation := blackboard.NewBlackBoard()
	investigation.Post(Clue{Description: "A fingerprint was found"})

	ready, processed := make(chan struct{}), make(chan struct{})
	var participant blackboard.Subscription
	participant = investigation.Subscribe(func(clue Clue) error {
		<-ready
		fmt.Println(clue.Description)
		participant.Cancel()
		close(processed)
		return nil
	})
	close(ready)
	<-processed

	// Output: A fingerprint was found
}

func ExampleBlackboard_Subscribe_filter() {
	investigation := blackboard.NewBlackBoard()
	if err := investigation.Post(1); err != nil {
		panic(err)
	}
	if err := investigation.Post(2); err != nil {
		panic(err)
	}
	processed := make(chan struct{})
	participant := investigation.Subscribe(func(value int) error {
		fmt.Println(value)
		close(processed)
		return nil
	}, blackboard.WithFilter(func(value int) bool {
		return value%2 == 0
	}))
	defer participant.Cancel()
	<-processed

	// Output: 2
}

func ExampleSubscription_ClearError() {
	investigation := blackboard.NewBlackBoard()
	investigation.Post(1)
	investigation.Post(2)
	processed := make(chan struct{})
	participant := investigation.Subscribe(func(value int) error {
		if value == 1 {
			return errors.New("cannot process 1")
		}
		fmt.Println("processed", value)
		close(processed)
		return nil
	})
	defer participant.Cancel()

	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for participant.Error() == nil {
		<-ticker.C
	}
	fmt.Println(participant.Error())
	participant.ClearError()
	<-processed

	// Output:
	// cannot process 1
	// processed 2
}
