package blackboard

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestSourceLifetimes(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()

		var events []int

		sub := b.Subscribe(func(value int) error {
			events = append(events, value)

			return nil
		}, WhenComplete(func(_ string) { events = append(events, -1) }))
		defer sub.Cancel()

		g.Expect(b.Post(0)).To(Succeed())
		first, second := openTestSource[int](b), openTestSource[int](b)
		err := b.Post(99)
		g.Expect(err).To(MatchError(ErrSourcesOpen))
		g.Expect(first.Post(1)).To(Succeed())
		first.Complete()
		first.Complete()
		g.Expect(first.Post(99)).To(MatchError(ErrSourceClosed))
		g.Expect(second.Post(2)).To(Succeed())
		synctest.Wait()
		g.Expect(events).To(Equal([]int{0, 1, -1, 2}))
		second.Complete()
		g.Expect(b.Post(3)).To(MatchError(ErrSourcesOpen))
		fresh := openTestSource[int](b)

		first.Complete()
		g.Expect(b.Post(99)).To(MatchError(ErrSourcesOpen))
		g.Expect(first.Post(99)).To(MatchError(ErrSourceClosed))
		g.Expect(fresh.Post(4)).To(Succeed())
		fresh.Complete()
		openTestSource[int](b).Complete()
		synctest.Wait()
		g.Expect(events).To(Equal([]int{0, 1, -1, 2, -1, 4, -1, -1}))
		g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{0, 1, 2, 4}))
	})
}

func TestDirectPostRemainsBlockedAfterSourceCloses(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	g.Expect(b.Post(1)).To(Succeed())
	source := openTestSource[int](b)
	source.Complete()
	g.Expect(b.Post(2)).To(MatchError(ErrSourcesOpen))
	g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{1}))
}

func TestNamedSourceRegistration(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	_, err := b.Open[int]("")
	g.Expect(err).To(MatchError(ErrSourceNameEmpty))
	g.Expect(b.Post(1)).To(Succeed())
	source, err := b.Open[int]("discovery")
	g.Expect(err).To(Succeed())
	_, err = b.Open[int]("discovery")
	g.Expect(err).To(MatchError(ErrSourceNameInUse))
	source.Complete()

	_, err = b.Open[int]("discovery")
	g.Expect(err).To(MatchError(ErrSourceNameInUse))
	other, err := b.Open[int]("analysis")
	g.Expect(err).To(Succeed())
	other.Complete()

	differentType, err := b.Open[string]("discovery")
	g.Expect(err).To(Succeed())
	differentType.Complete()

	differentBoard, err := NewBlackBoard().Open[int]("discovery")
	g.Expect(err).To(Succeed())
	differentBoard.Complete()
}

func TestNamedSourceConcurrentRegistration(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	const count = 32

	results := make(chan error, count)

	var work sync.WaitGroup
	for range count {
		work.Go(func() {
			source, err := b.Open[int]("shared")
			if err == nil {
				source.Complete()
			}

			results <- err
		})
	}

	work.Wait()
	close(results)

	successes := 0

	for err := range results {
		if err == nil {
			successes++
		} else {
			g.Expect(err).To(MatchError(ErrSourceNameInUse))
		}
	}

	g.Expect(successes).To(Equal(1))
}

func TestOpenPreservesExactTypeAndBoardIsolation(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	type clue string

	b, other := NewBlackBoard(), NewBlackBoard()

	source := openTestSource[clue](b)
	defer source.Cancel()

	g.Expect(b.Post(clue("rejected"))).To(MatchError(ErrSourcesOpen))
	g.Expect(b.Post("ordinary")).To(Succeed())
	g.Expect(b.Post[any](clue("interface"))).To(Succeed())
	g.Expect(other.Post(clue("other board"))).To(Succeed())
	g.Expect(source.Post(clue("accepted"))).To(Succeed())
	g.Expect(b.Query(func(clue) bool { return true })).To(Equal([]clue{"accepted"}))
}

func TestSourcePreservesNilAndZeroFacts(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	values := openTestSource[any](b)
	g.Expect(values.Post(nil)).To(Succeed())
	g.Expect(values.Post(0)).To(Succeed())
	g.Expect(values.Post(nil)).To(Succeed())
	values.Complete()

	pointers := openTestSource[*int](b)
	g.Expect(pointers.Post(nil)).To(Succeed())
	pointers.Complete()
	g.Expect(b.Query(func(any) bool { return true })).To(Equal([]any{nil, 0, nil}))
	g.Expect(b.Query(func(*int) bool { return true })).To(Equal([]*int{nil}))
}

func TestSourceRejectsZeroHandles(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	var source Source[int]

	g.Expect(func() { _ = source.Post(1) }).To(Panic())
	g.Expect(source.Complete).To(Panic())
	g.Expect(source.Cancel).To(Panic())
}

func TestSourceFirstTerminalCallWins(t *testing.T) {
	t.Parallel()

	for _, outcome := range []struct {
		name        string
		first, next func(Source[int])
		want        itemKind
	}{
		{"complete then cancel", Source[int].Complete, Source[int].Cancel, itemKindCompletion},
		{"cancel then complete", Source[int].Cancel, Source[int].Complete, itemKindCancellation},
	} {
		t.Run(outcome.name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)
			b := NewBlackBoard()
			source, err := b.Open[int]("producer")
			g.Expect(err).To(Succeed())

			outcome.first(source)
			outcome.next(source)

			g.Expect(source.Post(1)).To(MatchError(ErrSourceClosed))
			g.Expect(b.history[int]().items).To(Equal([]item[int]{
				{kind: outcome.want, sourceName: "producer"},
			}))
		})
	}
}

func TestSourceTerminalCallsRaceAcrossCopies(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	source, err := b.Open[int]("producer")
	g.Expect(err).To(Succeed())

	copied := source
	start := make(chan struct{})

	var work sync.WaitGroup

	work.Go(func() {
		<-start
		source.Complete()
	})
	work.Go(func() {
		<-start
		copied.Cancel()
	})
	close(start)
	work.Wait()

	g.Expect(b.history[int]().items).To(Or(
		Equal([]item[int]{{kind: itemKindCompletion, sourceName: "producer"}}),
		Equal([]item[int]{{kind: itemKindCancellation, sourceName: "producer"}}),
	))
	g.Expect(copied.Post(1)).To(MatchError(ErrSourceClosed))
}

func TestSourcePostRacesCancel(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	for range 50 {
		b := NewBlackBoard()
		source, err := b.Open[int]("producer")
		g.Expect(err).To(Succeed())

		start := make(chan struct{})

		var work sync.WaitGroup

		work.Go(func() {
			<-start

			err = source.Post(1)
		})
		work.Go(func() {
			<-start
			source.Cancel()
		})
		close(start)
		work.Wait()

		boundary := item[int]{kind: itemKindCancellation, sourceName: "producer"}
		if err == nil {
			g.Expect(b.history[int]().items).To(Equal([]item[int]{{kind: itemKindFact, fact: 1}, boundary}))
		} else {
			g.Expect(err).To(MatchError(ErrSourceClosed))
			g.Expect(b.history[int]().items).To(Equal([]item[int]{boundary}))
		}
	}
}

func TestOpenRejectsInvalidBoards(t *testing.T) {
	t.Parallel()

	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			NewWithT(t).Expect(func() { openTestSource[int](b) }).To(Panic())
		})
	}
}

func TestSourceCopiesCloseOnce(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source, peer := openTestSource[int](b), openTestSource[int](b)
		copied := source
		completions := 0

		sub := b.Subscribe(func(int) error { return nil },
			WhenComplete(func(_ string) { completions++ }))
		defer sub.Cancel()

		var work sync.WaitGroup
		for range 20 {
			work.Go(func() { copied.Complete() })
		}

		work.Wait()
		synctest.Wait()
		g.Expect(completions).To(Equal(1))
		g.Expect(peer.Post(1)).To(Succeed())
		g.Expect(b.Post(99)).To(MatchError(ErrSourcesOpen))
		peer.Complete()
		synctest.Wait()
		g.Expect(completions).To(Equal(2))
	})
}

func TestSourceConcurrentCloses(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()

		sources := make([]Source[int], 20)
		for i := range sources {
			sources[i] = openTestSource[int](b)
			g.Expect(sources[i].Post(i)).To(Succeed())
		}

		var got []int

		completions := 0

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)

			return nil
		}, WhenComplete(func(_ string) { completions++ }))
		defer sub.Cancel()

		start := make(chan struct{})

		var work sync.WaitGroup

		for _, source := range sources {
			for range 2 {
				work.Go(func() {
					<-start
					source.Complete()
				})
			}
		}

		close(start)
		work.Wait()
		synctest.Wait()
		g.Expect(got).To(Equal([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19}))
		g.Expect(completions).To(Equal(20))
		g.Expect(b.Post(20)).To(MatchError(ErrSourcesOpen))
	})
}

func TestSourcePostRacesOwnClose(t *testing.T) {
	t.Parallel()

	for range 50 {
		synctest.Test(t, func(t *testing.T) {
			g := NewWithT(t)
			b := NewBlackBoard()
			source := openTestSource[int](b)

			var events []int

			sub := b.Subscribe(func(value int) error {
				events = append(events, value)

				return nil
			}, WhenComplete(func(_ string) { events = append(events, -1) }))
			defer sub.Cancel()

			start := make(chan struct{})

			var (
				postError error
				work      sync.WaitGroup
			)
			work.Go(func() {
				<-start

				postError = source.Post(1)
			})
			work.Go(func() {
				<-start
				source.Complete()
			})
			close(start)
			work.Wait()
			synctest.Wait()

			if postError == nil {
				g.Expect(events).To(Equal([]int{1, -1}))
				g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{1}))
			} else {
				g.Expect(errors.Is(postError, ErrSourceClosed)).To(BeTrue())
				g.Expect(events).To(Equal([]int{-1}))
				g.Expect(b.Query(func(int) bool { return true })).To(BeEmpty())
			}
		})
	}
}

func TestSourceOpenRacesLastClose(t *testing.T) {
	t.Parallel()

	for _, order := range []string{"open first", "close first", "overlap"} {
		t.Run(order, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()
				old := openTestSource[int](b)

				var events []int

				sub := b.Subscribe(func(value int) error {
					events = append(events, value)

					return nil
				}, WhenComplete(func(_ string) { events = append(events, -1) }))
				defer sub.Cancel()

				start, opened, closed := make(chan struct{}), make(chan struct{}), make(chan struct{})

				var (
					fresh Source[int]
					work  sync.WaitGroup
				)
				work.Go(func() {
					<-start

					if order == "close first" {
						<-closed
					}

					fresh = openTestSource[int](b)

					close(opened)
				})
				work.Go(func() {
					<-start

					if order == "open first" {
						<-opened
					}

					old.Complete()
					close(closed)
				})
				close(start)
				work.Wait()
				old.Complete()
				g.Expect(b.Post(99)).To(MatchError(ErrSourcesOpen))
				g.Expect(fresh.Post(1)).To(Succeed())
				fresh.Complete()
				synctest.Wait()
				g.Expect(events).To(Equal([]int{-1, 1, -1}))
			})
		})
	}
}

func TestSourceRegistrationRacesDirectPost(t *testing.T) {
	t.Parallel()

	for _, order := range []string{"post first", "open first", "overlap"} {
		t.Run(order, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()

				var events []int

				sub := b.Subscribe(func(value int) error {
					events = append(events, value)

					return nil
				}, WhenComplete(func(_ string) { events = append(events, -1) }))
				defer sub.Cancel()

				start, posted, opened := make(chan struct{}), make(chan struct{}), make(chan struct{})

				var (
					source    Source[int]
					postError error
					work      sync.WaitGroup
				)
				work.Go(func() {
					<-start

					if order == "post first" {
						<-posted
					}

					source = openTestSource[int](b)

					close(opened)
				})
				work.Go(func() {
					<-start

					if order == "open first" {
						<-opened
					}

					postError = b.Post(1)

					close(posted)
				})
				close(start)
				work.Wait()

				g.Expect(source.Post(2)).To(Succeed())
				source.Complete()
				synctest.Wait()

				if postError == nil {
					g.Expect(order).NotTo(Equal("open first"))
					g.Expect(events).To(Equal([]int{1, 2, -1}))
				} else {
					g.Expect(order).NotTo(Equal("post first"))
					g.Expect(postError).To(MatchError(ErrSourcesOpen))
					g.Expect(events).To(Equal([]int{2, -1}))
				}
			})
		})
	}
}

func TestSourceClosureRacesDirectPost(t *testing.T) {
	t.Parallel()

	for range 50 {
		synctest.Test(t, func(t *testing.T) {
			g := NewWithT(t)
			b := NewBlackBoard()
			source := openTestSource[int](b)

			var events []int

			sub := b.Subscribe(func(value int) error {
				events = append(events, value)

				return nil
			}, WhenComplete(func(_ string) { events = append(events, -1) }))
			defer sub.Cancel()

			start := make(chan struct{})

			var (
				postError error
				work      sync.WaitGroup
			)
			work.Go(func() {
				<-start

				postError = b.Post(1)
			})
			work.Go(func() {
				<-start
				source.Complete()
			})
			close(start)
			work.Wait()
			synctest.Wait()
			g.Expect(postError).To(MatchError(ErrSourcesOpen))
			g.Expect(events).To(Equal([]int{-1}))
		})
	}
}
