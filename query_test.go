package blackboard

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestAllPreservesAppendOrderAcrossSources(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	first := openTestSource[int](b)
	g.Expect(first.Post(3)).To(Succeed())
	g.Expect(first.Post(2)).To(Succeed())
	first.Complete()

	second := openTestSource[int](b)
	g.Expect(second.Post(3)).To(Succeed())
	second.Cancel()

	third := openTestSource[int](b)
	defer third.Cancel()

	g.Expect(third.Post(0)).To(Succeed())

	g.Expect(b.All[int]()).To(Equal([]int{3, 2, 3, 0}))
}

func TestAllSeparatesExactTypesAndBoards(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	first, second := NewBlackBoard(), NewBlackBoard()

	g.Expect(first.Post("concrete")).To(Succeed())
	g.Expect(first.Post[any]("interface")).To(Succeed())
	g.Expect(first.Post[any](nil)).To(Succeed())
	g.Expect(second.Post[any]("another cause")).To(Succeed())

	g.Expect(first.All[any]()).To(Equal([]any{"interface", nil}))
}

func TestAllEmptyTypeRemainsOpen(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	g.Expect(b.All[int]()).To(BeEmpty())
	g.Expect(b.Post(1)).To(Succeed())
	g.Expect(b.All[int]()).To(Equal([]int{1}))
}

func TestAllResultStorageIsIndependent(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	value := new(int)
	g.Expect(b.Post(value)).To(Succeed())

	first, peer := b.All[*int](), b.All[*int]()
	g.Expect(first).To(HaveLen(1))
	g.Expect(first[0]).To(BeIdenticalTo(value))
	first[0] = nil

	g.Expect(peer).To(Equal([]*int{value}))
	g.Expect(b.All[*int]()).To(Equal([]*int{value}))
}

func TestAllRejectsInvalidBoards(t *testing.T) {
	t.Parallel()

	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)

			g.Expect(func() { b.All[int]() }).To(Panic())
		})
	}
}

func TestQueryFiltersInAppendOrder(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	b := NewBlackBoard()
	for _, value := range []int{3, 2, 3, 4} {
		g.Expect(b.Post(value)).To(Succeed())
	}

	var examined []int

	got := b.Query(func(value int) bool {
		examined = append(examined, value)

		return value%2 != 0
	})

	g.Expect(examined).To(Equal([]int{3, 2, 3, 4}))
	g.Expect(got).To(Equal([]int{3, 3}))
}

func TestQueryIgnoresBoundaries(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	openTestSource[int](b).Complete()
	openTestSource[int](b).Cancel()

	calls := 0

	g.Expect(b.Query(func(int) bool {
		calls++

		return true
	})).To(BeEmpty())
	g.Expect(calls).To(BeZero())

	first := openTestSource[int](b)
	g.Expect(first.Post(0)).To(Succeed())
	g.Expect(first.Post(2)).To(Succeed())
	first.Cancel()

	second := openTestSource[int](b)
	g.Expect(second.Post(2)).To(Succeed())
	second.Complete()

	var examined []int

	got := b.Query(func(value int) bool {
		examined = append(examined, value)

		return true
	})

	g.Expect(examined).To(Equal([]int{0, 2, 2}))
	g.Expect(got).To(Equal([]int{0, 2, 2}))
	got[0] = 99

	g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{0, 2, 2}))
}

func TestQuerySeparatesExactTypesAndBoards(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	type clue string

	first, second := NewBlackBoard(), NewBlackBoard()
	g.Expect(first.Post("ordinary")).To(Succeed())
	g.Expect(first.Post(clue("distinct"))).To(Succeed())
	g.Expect(first.Post[any]("interface")).To(Succeed())
	g.Expect(second.Post("another cause")).To(Succeed())
	g.Expect(first.Query(func(string) bool { return true })).To(Equal([]string{"ordinary"}))
	g.Expect(first.Query(func(clue) bool { return true })).To(Equal([]clue{"distinct"}))
	g.Expect(first.Query(func(any) bool { return true })).To(Equal([]any{"interface"}))
	g.Expect(second.Query(func(string) bool { return true })).To(Equal([]string{"another cause"}))
}

func TestQueryPreservesNilValues(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	value := new(int)
	b := NewBlackBoard()
	g.Expect(b.Post[any](value)).To(Succeed())
	openTestSource[any](b).Complete()
	source := openTestSource[any](b)
	g.Expect(source.Post(nil)).To(Succeed())
	source.Complete()
	openTestSource[any](b).Complete()
	openTestSource[any](b).Complete()
	g.Expect(b.Post[*int](nil)).To(Succeed())
	openTestSource[*int](b).Complete()
	g.Expect(b.Query(func(any) bool { return true })).To(Equal([]any{value, nil}))
	g.Expect(b.Query(func(value any) bool { return value == nil })).To(Equal([]any{nil}))
	g.Expect(b.Query(func(value *int) bool { return value == nil })).To(Equal([]*int{nil}))
}

func TestQueryEmptyAndCompletedHistories(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		entries  []int
		complete bool
		accept   bool
		want     []int
	}{
		{name: "empty open", accept: true},
		{name: "empty completed", complete: true, accept: true},
		{name: "no matches", entries: []int{1, 2}},
		{name: "completed", entries: []int{1, 2}, complete: true, accept: true, want: []int{1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)

			b := NewBlackBoard()
			for _, value := range tc.entries {
				g.Expect(b.Post(value)).To(Succeed())
			}

			if tc.complete {
				openTestSource[int](b).Complete()
			}

			got := b.Query(func(int) bool { return tc.accept })
			if len(tc.want) == 0 {
				g.Expect(got).To(BeEmpty())
			} else {
				g.Expect(got).To(Equal(tc.want))
			}

			if tc.complete {
				source := openTestSource[int](b)
				g.Expect(source.Post(3)).To(Succeed())
				source.Complete()
			} else {
				g.Expect(b.Post(3)).To(Succeed())
			}
		})
	}
}

func TestQueryRejectsNilPredicate(t *testing.T) {
	t.Parallel()

	for name, populated := range map[string]bool{"empty": false, "populated": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)

			b := NewBlackBoard()
			if populated {
				g.Expect(b.Post(1)).To(Succeed())
			}

			g.Expect(func() { b.Query[int](nil) }).To(Panic())
		})
	}
}

func TestQueryRejectsInvalidBoardsBeforePredicate(t *testing.T) {
	t.Parallel()

	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)
			called := false

			g.Expect(func() {
				b.Query(func(int) bool {
					called = true

					return true
				})
			}).To(Panic())
			g.Expect(called).To(BeFalse())
		})
	}
}

func TestQueryResultStorageIsIndependent(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)

		b := NewBlackBoard()
		for _, value := range []int{1, 2, 3} {
			g.Expect(b.Post(value)).To(Succeed())
		}

		first := b.Query(func(value int) bool { return value%2 != 0 })
		peer := b.Query(func(int) bool { return true })

		g.Expect(first).To(Equal([]int{1, 3}))
		first[0] = 99
		first = append(first, 4)
		first[0], first[1] = first[1], first[0]
		g.Expect(first).To(Equal([]int{3, 99, 4}))
		g.Expect(peer).To(Equal([]int{1, 2, 3}))
		g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{1, 2, 3}))

		sub, replay := capture[int](b)
		defer sub.Cancel()

		synctest.Wait()
		g.Expect(*replay).To(Equal([]int{1, 2, 3}))
	})
}

func TestQueryPreservesShallowReferences(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	type clue struct{ name string }

	value := &clue{name: "initial"}
	b := NewBlackBoard()
	g.Expect(b.Post(value)).To(Succeed())
	got := b.Query(func(*clue) bool { return true })
	g.Expect(got).To(HaveLen(1))
	g.Expect(got[0]).To(BeIdenticalTo(value))
	got[0].name = "revised"
	again := b.Query(func(value *clue) bool { return value.name == "revised" })
	g.Expect(again).To(Equal([]*clue{value}))
}

func TestQueryEmptyTypeRemainsOpen(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	g.Expect(b.Query(func(int) bool { return true })).To(BeEmpty())
	g.Expect(b.Post(1)).To(Succeed())
	g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{1}))
}

func TestQuerySnapshotExcludesPostsDuringFiltering(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())
		g.Expect(b.Post(2)).To(Succeed())

		entered, release := make(chan struct{}), make(chan struct{})
		result := make(chan []int)

		var examined []int

		go func() {
			result <- b.Query(func(value int) bool {
				examined = append(examined, value)
				if value == 1 {
					close(entered)
					<-release
				}

				return true
			})
		}()

		<-entered
		g.Expect(b.Post(3)).To(Succeed())
		openTestSource[int](b).Complete()
		close(release)
		g.Expect(<-result).To(Equal([]int{1, 2}))
		g.Expect(examined).To(Equal([]int{1, 2}))
		g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{1, 2, 3}))
	})
}

func TestQueryPredicateCanUseItsOwnType(t *testing.T) {
	t.Parallel()

	for name, action := range map[string]func(Gomega, *Blackboard){
		"post": func(g Gomega, b *Blackboard) {
			g.Expect(b.Post(3)).To(Succeed())
		},
		"source lifetime": func(g Gomega, b *Blackboard) {
			source := openTestSource[int](b)
			g.Expect(source.Post(3)).To(Succeed())
			source.Complete()
		},
		"nested query": func(g Gomega, b *Blackboard) {
			g.Expect(b.Query(func(value int) bool { return value == 2 })).To(Equal([]int{2}))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()
				g.Expect(b.Post(1)).To(Succeed())
				g.Expect(b.Post(2)).To(Succeed())

				var examined []int

				got := b.Query(func(value int) bool {
					examined = append(examined, value)
					if value == 1 {
						action(g, b)
					}

					return true
				})

				g.Expect(examined).To(Equal([]int{1, 2}))
				g.Expect(got).To(Equal([]int{1, 2}))
			})
		})
	}
}

func TestQueryFromSubscriptionCallback(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())
		g.Expect(b.Post(2)).To(Succeed())

		var snapshots [][]int

		sub := b.Subscribe(func(int) error {
			snapshots = append(snapshots, b.Query(func(int) bool { return true }))

			return nil
		})
		defer sub.Cancel()

		synctest.Wait()
		g.Expect(snapshots).To(Equal([][]int{{1, 2}, {1, 2}}))
	})
}

func TestQueryDoesNotWaitForOrAdvanceBlockedSubscriber(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())
		g.Expect(b.Post(2)).To(Succeed())

		entered, release := make(chan struct{}), make(chan struct{})

		var processed []int

		sub := b.Subscribe(func(value int) error {
			processed = append(processed, value)
			if value == 1 {
				close(entered)
				<-release
			}

			return nil
		})
		defer sub.Cancel()

		<-entered
		g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{1, 2}))
		g.Expect(processed).To(Equal([]int{1}))
		close(release)
		synctest.Wait()
		g.Expect(processed).To(Equal([]int{1, 2}))
	})
}

func TestQueryDoesNotResumeErroredSubscriber(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())
		g.Expect(b.Post(2)).To(Succeed())

		failure := errors.New("paused")

		var processed []int

		sub := b.Subscribe(func(value int) error {
			processed = append(processed, value)
			if value == 1 {
				return failure
			}

			return nil
		})
		defer sub.Cancel()

		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(failure))
		g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{1, 2}))
		synctest.Wait()
		g.Expect(processed).To(Equal([]int{1}))
		g.Expect(sub.Error()).To(BeIdenticalTo(failure))
		sub.ClearError()
		synctest.Wait()
		g.Expect(processed).To(Equal([]int{1, 2}))
		g.Expect(sub.Error()).To(Succeed())
	})
}

func TestQueryPredicatePanicPropagatesWithoutHoldingLocks(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())
		g.Expect(b.Post(2)).To(Succeed())

		failure := errors.New("predicate panic")

		var examined []int

		g.Expect(func() {
			b.Query(func(value int) bool {
				examined = append(examined, value)
				if value == 1 {
					panic(failure)
				}

				return true
			})
		}).To(PanicWith(failure))
		g.Expect(examined).To(Equal([]int{1}))
		g.Expect(b.Post(3)).To(Succeed())
		openTestSource[int](b).Complete()
		g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{1, 2, 3}))
	})
}

func TestQueryConcurrentSnapshotsAreHistoryPrefixes(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(0)).To(Succeed())
		source := openTestSource[int](b)
		drained := make(chan struct{})

		var replay []int

		sub := b.Subscribe(func(value int) error {
			replay = append(replay, value)

			return nil
		}, WhenComplete(func(_ string) { close(drained) }))
		defer sub.Cancel()

		start, posted := make(chan struct{}), make(chan struct{}, 1)

		var (
			accepted      [4][]int
			postErrors    [4]error
			snapshots     [4][][]int
			controlErrors [25]error
			work          sync.WaitGroup
		)
		for i := range accepted {
			work.Go(func() {
				<-start

				for j := range 25 {
					value := i*25 + j + 1
					if err := source.Post(value); err != nil {
						postErrors[i] = err

						return
					}

					accepted[i] = append(accepted[i], value)

					select {
					case posted <- struct{}{}:
					default:
					}
				}
			})
		}

		for i := range snapshots {
			work.Go(func() {
				<-start

				for range 25 {
					snapshots[i] = append(snapshots[i],
						b.Query(func(int) bool { return true }),
						b.All[int](),
					)
				}
			})
		}

		work.Go(func() {
			<-start
			<-posted
			source.Complete()
		})
		work.Go(func() {
			<-start

			peer := b.Subscribe(func(int) error { return nil })
			defer peer.Cancel()

			for i := range controlErrors {
				controlErrors[i] = sub.Error()
				sub.ClearError()
				peer.Cancel()
			}
		})
		close(start)
		work.Wait()
		<-drained

		g.Expect(postErrors).To(HaveEach(Or(Succeed(), MatchError(ErrSourceClosed))))

		want := append([]int{0}, slices.Concat(accepted[:]...)...)
		g.Expect(replay).To(ConsistOf(want))

		for _, snapshot := range slices.Concat(snapshots[:]...) {
			g.Expect(snapshot).NotTo(BeEmpty())
			g.Expect(len(snapshot)).To(BeNumerically("<=", len(replay)))
			g.Expect(snapshot).To(Equal(replay[:len(snapshot)]))
		}

		g.Expect(controlErrors).To(HaveEach(Succeed()))
	})
}
