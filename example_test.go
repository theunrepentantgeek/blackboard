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
	odd := board.Query(func(value int) bool { return value%2 != 0 })
	fmt.Println(odd)

	// Output: [3 3]
}

func ExampleBlackboard_CreateIndex() {
	type Clue struct {
		ID          string
		Description string
	}

	board := blackboard.NewBlackBoard()
	for _, clue := range []Clue{
		{ID: "fingerprint", Description: "A fingerprint was found"},
		{ID: "footprint", Description: "A muddy footprint"},
		{ID: "footprint", Description: "Another muddy footprint"},
	} {
		if err := board.Post(clue); err != nil {
			fmt.Println(err)
			return
		}
	}

	byID := board.CreateIndex(func(clue Clue) string { return clue.ID })
	if clue, ok := byID.GetByKey("fingerprint"); ok {
		fmt.Println(clue.Description)
	}
	_, ok := byID.GetByKey("footprint")
	fmt.Println(ok, len(byID.Lookup("footprint")))

	// Output:
	// A fingerprint was found
	// false 2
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

func ExampleOnError() {
	run := func() error {
		board := blackboard.NewBlackBoard()
		source := board.Open[int]()
		defer source.Close()
		for _, value := range []int{1, 2} {
			if err := source.Post(value); err != nil {
				return err
			}
		}
		done := make(chan struct{})
		participant := board.Subscribe(func(value int) error {
			if value == 1 {
				return errors.New("cannot process 1")
			}
			fmt.Println("processed", value)
			return nil
		}, blackboard.OnError(func(err error) blackboard.ErrorResult {
			fmt.Println("skipped:", err)
			return blackboard.ContinueSubscription
		}), blackboard.WhenComplete(func() { done <- struct{}{} }))
		defer participant.Cancel()
		source.Close()
		<-done
		return nil
	}
	if err := run(); err != nil {
		fmt.Println(err)
	}

	// Output:
	// skipped: cannot process 1
	// processed 2
}

func ExampleAfterCancelation() {
	board := blackboard.NewBlackBoard()
	if err := board.Post(21); err != nil {
		fmt.Println(err)
		return
	}

	results := make(chan int)
	participant := board.Subscribe(func(value int) error {
		results <- value * 2
		return nil
	}, blackboard.AfterCancelation(func() { close(results) }))

	fmt.Println(<-results)
	participant.Cancel()
	_, open := <-results
	fmt.Println("output closed:", !open)

	// Output:
	// 42
	// output closed: true
}

func ExampleBlackboard_Open() {
	run := func() error {
		investigation := blackboard.NewBlackBoard()
		boundaries := make(chan struct{}, 1)
		participant := investigation.Subscribe(func(value int) error {
			fmt.Println(value * 2)
			return nil
		}, blackboard.WhenComplete(func() { boundaries <- struct{}{} }))
		defer participant.Cancel()

		// Register overlapping producers before either can finish.
		first, second := investigation.Open[int](), investigation.Open[int]()
		defer first.Close()
		defer second.Close()
		if err := first.Post(1); err != nil {
			return err
		}
		first.Close()
		if err := second.Post(2); err != nil {
			return err
		}
		second.Close()
		<-boundaries
		fmt.Println("boundary")

		fresh := investigation.Open[int]()
		defer fresh.Close()
		if err := fresh.Post(3); err != nil {
			return err
		}
		fresh.Close()
		<-boundaries
		fmt.Println("boundary")
		return nil
	}
	if err := run(); err != nil {
		fmt.Println(err)
	}

	// Output:
	// 2
	// 4
	// boundary
	// 6
	// boundary
}
