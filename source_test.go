package blackboard

import (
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

		b.Post(0)
		first, second := openTestSource[int](b), openTestSource[int](b)

		g.Expect(func() { b.Post(99) }).To(PanicWith(BeIdenticalTo(ErrSourcesOpen)))
		first.Post(1)
		first.Complete()
		first.Complete()
		g.Expect(func() { first.Post(99) }).To(PanicWith(BeIdenticalTo(ErrSourceClosed)))
		second.Post(2)
		synctest.Wait()
		g.Expect(events).To(Equal([]int{0, 1, -1, 2}))
		second.Complete()
		g.Expect(func() { b.Post(3) }).To(PanicWith(BeIdenticalTo(ErrSourcesOpen)))

		fresh := openTestSource[int](b)

		first.Complete()
		g.Expect(func() { b.Post(99) }).To(PanicWith(BeIdenticalTo(ErrSourcesOpen)))
		g.Expect(func() { first.Post(99) }).To(PanicWith(BeIdenticalTo(ErrSourceClosed)))
		fresh.Post(4)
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
	b.Post(1)
	source := openTestSource[int](b)
	source.Complete()
	g.Expect(func() { b.Post(2) }).To(PanicWith(BeIdenticalTo(ErrSourcesOpen)))
	g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{1}))
}

func TestNamedSourceRegistration(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	_, err := b.Open[int]("")
	g.Expect(err).To(MatchError(ErrSourceNameEmpty))
	b.Post(1)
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

func TestClaimRejectsStandaloneSources(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	connector := b.MustOpenConnector("scanner")
	g.Expect(connector.Connect[int]()).To(Succeed())

	_, err := b.Open[int]("scanner")
	g.Expect(err).To(MatchError(ErrSourceNameInUse))
	g.Expect(err.Error()).To(ContainSubstring("scanner"))

	_, err = b.Open[string]("scanner")
	g.Expect(err).To(MatchError(ErrSourceNameInUse))
	b.Post("still unregistered")
	g.Expect(b.history[string]().items).To(Equal([]item[string]{
		{kind: itemKindFact, fact: "still unregistered"},
	}))

	connector.Complete()

	_, err = b.Open[bool]("scanner")
	g.Expect(err).To(MatchError(ErrSourceNameInUse))

	other, err := NewBlackBoard().Open[int]("scanner")
	g.Expect(err).To(Succeed())
	other.Complete()
}

func TestClaimRacesStandaloneRegistration(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	for range 32 {
		b := NewBlackBoard()
		start := make(chan struct{})

		var (
			connector *Connector
			source    Source[int]
			openErr   error
			claimErr  error
			work      sync.WaitGroup
		)

		work.Go(func() {
			<-start

			source, openErr = b.Open[int]("scanner")
		})
		work.Go(func() {
			<-start

			connector, claimErr = b.OpenConnector("scanner")
		})
		close(start)
		work.Wait()

		if openErr == nil {
			g.Expect(claimErr).To(MatchError(ErrSourceNameInUse))
			g.Expect(connector).To(BeNil())
			source.Post(1)
			source.Complete()
			g.Expect(b.All[int]()).To(Equal([]int{1}))
		} else {
			g.Expect(openErr).To(MatchError(ErrSourceNameInUse))
			g.Expect(claimErr).To(Succeed())
			g.Expect(connector.Connect[int]()).To(Succeed())
			connector.Complete()
		}
	}
}

func TestOpenPreservesExactTypeAndBoardIsolation(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	type clue string

	b, other := NewBlackBoard(), NewBlackBoard()

	source := openTestSource[clue](b)
	defer source.Cancel()

	g.Expect(func() { b.Post(clue("rejected")) }).To(PanicWith(BeIdenticalTo(ErrSourcesOpen)))
	b.Post("ordinary")
	b.Post[any](clue("interface"))
	other.Post(clue("other board"))
	source.Post(clue("accepted"))
	g.Expect(b.Query(func(clue) bool { return true })).To(Equal([]clue{"accepted"}))
}

func TestSourcePreservesNilAndZeroFacts(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	values := openTestSource[any](b)
	values.Post(nil)
	values.Post(0)
	values.Post(nil)
	values.Complete()

	pointers := openTestSource[*int](b)
	pointers.Post(nil)
	pointers.Complete()
	g.Expect(b.Query(func(any) bool { return true })).To(Equal([]any{nil, 0, nil}))
	g.Expect(b.Query(func(*int) bool { return true })).To(Equal([]*int{nil}))
}

func TestSourceRejectsZeroHandles(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	var source Source[int]

	g.Expect(func() { source.Post(1) }).To(Panic())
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

			g.Expect(func() { source.Post(1) }).To(PanicWith(BeIdenticalTo(ErrSourceClosed)))
			g.Expect(b.All[int]()).To(BeEmpty())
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
	g.Expect(func() { copied.Post(1) }).To(PanicWith(BeIdenticalTo(ErrSourceClosed)))
}

func TestSourcePostRacesCancel(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	for range 50 {
		b := NewBlackBoard()
		source, err := b.Open[int]("producer")
		g.Expect(err).To(Succeed())

		start := make(chan struct{})

		var (
			postPanic any
			work      sync.WaitGroup
		)

		work.Go(func() {
			<-start

			postPanic = capturePanic(func() { source.Post(1) })
		})
		work.Go(func() {
			<-start
			source.Cancel()
		})
		close(start)
		work.Wait()

		boundary := item[int]{kind: itemKindCancellation, sourceName: "producer"}
		if postPanic == nil {
			g.Expect(b.history[int]().items).To(Equal([]item[int]{{kind: itemKindFact, fact: 1}, boundary}))
		} else {
			g.Expect(postPanic).To(BeIdenticalTo(ErrSourceClosed))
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
		peer.Post(1)
		g.Expect(func() { b.Post(99) }).To(PanicWith(BeIdenticalTo(ErrSourcesOpen)))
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
			sources[i].Post(i)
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
		g.Expect(func() { b.Post(20) }).To(PanicWith(BeIdenticalTo(ErrSourcesOpen)))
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
				postPanic any
				work      sync.WaitGroup
			)
			work.Go(func() {
				<-start

				postPanic = capturePanic(func() { source.Post(1) })
			})
			work.Go(func() {
				<-start
				source.Complete()
			})
			close(start)
			work.Wait()
			synctest.Wait()

			if postPanic == nil {
				g.Expect(events).To(Equal([]int{1, -1}))
				g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{1}))
			} else {
				g.Expect(postPanic).To(BeIdenticalTo(ErrSourceClosed))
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
				g.Expect(func() { b.Post(99) }).To(PanicWith(BeIdenticalTo(ErrSourcesOpen)))
				fresh.Post(1)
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
					postPanic any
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

					postPanic = capturePanic(func() { b.Post(1) })

					close(posted)
				})
				close(start)
				work.Wait()

				source.Post(2)
				source.Complete()
				synctest.Wait()

				if postPanic == nil {
					g.Expect(order).NotTo(Equal("open first"))
					g.Expect(events).To(Equal([]int{1, 2, -1}))
				} else {
					g.Expect(order).NotTo(Equal("post first"))
					g.Expect(postPanic).To(BeIdenticalTo(ErrSourcesOpen))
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
				postPanic any
				work      sync.WaitGroup
			)
			work.Go(func() {
				<-start

				postPanic = capturePanic(func() { b.Post(1) })
			})
			work.Go(func() {
				<-start
				source.Complete()
			})
			close(start)
			work.Wait()
			synctest.Wait()
			g.Expect(postPanic).To(BeIdenticalTo(ErrSourcesOpen))
			g.Expect(events).To(Equal([]int{-1}))
		})
	}
}

func capturePanic(call func()) (value any) {
	defer func() { value = recover() }()

	call()

	return nil
}
