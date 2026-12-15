package blackboard_test

import (
	"errors"
	"fmt"
	"time"

	"github.com/theunrepentantgeek/blackboard"
)

func ExampleBlackboard_Query() {
	board := blackboard.NewBlackBoard()
	for _, value := range []int{3, 2, 3, 4} {
		if err := board.Post(value); err != nil {
			fmt.Println(err)
			return
		}
	}
	board.Complete[int]()
	odd := board.Query(func(value int) bool { return value%2 != 0 })
	fmt.Println(odd)

	// Output: [3 3]
}

func ExampleBlackboard_Subscribe() {
	run := func() error {
		type Clue struct{ Description string }

		investigation := blackboard.NewBlackBoard()
		if err := investigation.Post(Clue{Description: "A fingerprint was found"}); err != nil {
			return fmt.Errorf("post initial clue: %w", err)
		}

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
		return nil
	}
	if err := run(); err != nil {
		fmt.Println(err)
	}

	// Output: A fingerprint was found
}

func ExampleBlackboard_Subscribe_filter() {
	run := func() error {
		investigation := blackboard.NewBlackBoard()
		if err := investigation.Post(1); err != nil {
			return fmt.Errorf("post 1: %w", err)
		}
		if err := investigation.Post(2); err != nil {
			return fmt.Errorf("post 2: %w", err)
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
		return nil
	}
	if err := run(); err != nil {
		fmt.Println(err)
	}

	// Output: 2
}

func ExampleSubscription_ClearError() {
	run := func() error {
		investigation := blackboard.NewBlackBoard()
		if err := investigation.Post(1); err != nil {
			return fmt.Errorf("post 1: %w", err)
		}
		if err := investigation.Post(2); err != nil {
			return fmt.Errorf("post 2: %w", err)
		}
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
		return nil
	}
	if err := run(); err != nil {
		fmt.Println(err)
	}

	// Output:
	// cannot process 1
	// processed 2
}

func ExampleBlackboard_Complete() {
	run := func() error {
		investigation := blackboard.NewBlackBoard()
		results := make(chan int)
		participant := investigation.Subscribe(func(value int) error {
			results <- value * 2
			return nil
		}, blackboard.WhenComplete(func() { close(results) }))
		defer participant.Cancel()

		for _, value := range []int{1, 2} {
			if err := investigation.Post(value); err != nil {
				return fmt.Errorf("post %d: %w", value, err)
			}
		}
		investigation.Complete[int]()
		for result := range results {
			fmt.Println(result)
		}
		return nil
	}
	if err := run(); err != nil {
		fmt.Println(err)
	}

	// Output:
	// 2
	// 4
}
