package blackboard_test

import (
	"errors"
	"fmt"
	"time"

	"github.com/theunrepentantgeek/blackboard"
)

func ExampleBlackboard_All() {
	board := blackboard.NewBlackBoard()
	for _, value := range []int{3, 2, 3} {
		board.Post(value)
	}

	fmt.Println(board.All[int]())

	// Output: [3 2 3]
}

func ExampleBlackboard_Query() {
	board := blackboard.NewBlackBoard()
	for _, value := range []int{3, 2, 3, 4} {
		board.Post(value)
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
		board.Post(clue)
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
	investigation.Post(1)
	investigation.Post(2)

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
	for _, value := range []int{1, 2} {
		investigation.Post(value)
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

	// Output:
	// cannot process 1
	// processed 2
}

func ExampleOnError() {
	board := blackboard.NewBlackBoard()

	source, err := board.Open[int]("numbers")
	if err != nil {
		fmt.Println(err)

		return
	}
	defer source.Cancel()

	for _, value := range []int{1, 2} {
		source.Post(value)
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
	}), blackboard.WhenComplete(func(_ string) { done <- struct{}{} }))
	defer participant.Cancel()

	source.Complete()
	<-done

	// Output:
	// skipped: cannot process 1
	// processed 2
}

func ExampleAfterCancelation() {
	board := blackboard.NewBlackBoard()
	board.Post(21)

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

func ExampleConnector() {
	type Module struct{ Path string }

	type Diagnostic struct{ Message string }

	board := blackboard.NewBlackBoard()
	done := make(chan struct{}, 1)

	participant := board.Subscribe(func(d Diagnostic) error {
		fmt.Println(d.Message)

		return nil
	}, blackboard.WhenAllSourcesComplete(func() { done <- struct{}{} }, "scanner"))
	defer participant.Cancel()

	scanner := board.MustOpenConnector("scanner")
	defer scanner.Cancel()

	scanner.MustConnect[Module]()
	scanner.MustConnect[Diagnostic]()
	scanner.Post(Module{Path: "example.org/app"})
	scanner.Complete()

	<-done
	fmt.Println(board.All[Module]()[0].Path)
	fmt.Println("scanner finished with no diagnostics")

	// Output:
	// example.org/app
	// scanner finished with no diagnostics
}

func ExampleBlackboard_Open() {
	investigation := blackboard.NewBlackBoard()
	outcomes := make(chan string, 1)

	participant := investigation.Subscribe(func(value int) error {
		fmt.Println(value * 2)

		return nil
	}, blackboard.WhenComplete(func(name string) { outcomes <- name + " completed" }),
		blackboard.WhenCancelled(func(name string) { outcomes <- name + " canceled" }))
	defer participant.Cancel()

	first, err := investigation.Open[int]("first")
	if err != nil {
		fmt.Println(err)

		return
	}
	defer first.Cancel()

	second, err := investigation.Open[int]("second")
	if err != nil {
		fmt.Println(err)

		return
	}
	defer second.Cancel()

	first.Post(1)
	first.Complete()
	fmt.Println(<-outcomes)

	second.Post(2)
	second.Cancel()
	fmt.Println(<-outcomes)

	fresh, err := investigation.Open[int]("fresh")
	if err != nil {
		fmt.Println(err)

		return
	}
	defer fresh.Cancel()

	fresh.Post(3)
	fresh.Complete()
	fmt.Println(<-outcomes)

	// Output:
	// 2
	// first completed
	// 4
	// second canceled
	// 6
	// fresh completed
}

func ExampleWhenAllSourcesComplete() {
	board := blackboard.NewBlackBoard()

	const watched = "static"

	source, err := board.Open[int](watched)
	if err != nil {
		fmt.Println(err)

		return
	}
	defer source.Cancel()

	outcome := make(chan string, 1)
	laterFact := make(chan struct{})

	sub := board.Subscribe(func(value int) error {
		fmt.Println(value)

		if value == 2 {
			close(laterFact)
		}

		return nil
	}, blackboard.WhenAllSourcesComplete(func() { outcome <- watched + " complete" }, watched),
		blackboard.WhenCancelled(func(name string) {
			if name == watched {
				outcome <- name + " canceled"
			}
		}))
	defer sub.Cancel()

	source.Post(1)
	source.Complete()
	fmt.Println(<-outcome)

	later, err := board.Open[int]("dynamic")
	if err != nil {
		fmt.Println(err)

		return
	}
	defer later.Cancel()

	later.Post(2)
	<-laterFact

	// Output:
	// 1
	// static complete
	// 2
}
