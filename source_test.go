package blackboard

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestSourceLifetimes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		var events []int
		sub := b.Subscribe(func(value int) error {
			events = append(events, value)
			return nil
		}, WhenComplete(func() { events = append(events, -1) }))
		defer sub.Cancel()
		g.Expect(b.Post(0)).To(Succeed())
		first, second := b.Open[int](), b.Open[int]()
		err := b.Post(99)
		g.Expect(err).To(MatchError(ErrSourcesOpen))
		g.Expect(err).To(MatchError("blackboard: fact type has open sources"))
		g.Expect(first.Post(1)).To(Succeed())
		first.Close()
		first.Close()
		g.Expect(first.Post(99)).To(MatchError(ErrSourceClosed))
		g.Expect(second.Post(2)).To(Succeed())
		synctest.Wait()
		g.Expect(events).To(Equal([]int{0, 1, 2}))
		second.Close()
		g.Expect(b.Post(3)).To(Succeed())
		fresh := b.Open[int]()
		first.Close()
		g.Expect(b.Post(99)).To(MatchError(ErrSourcesOpen))
		g.Expect(first.Post(99)).To(MatchError(ErrSourceClosed))
		g.Expect(fresh.Post(4)).To(Succeed())
		fresh.Close()
		b.Open[int]().Close()
		synctest.Wait()
		g.Expect(events).To(Equal([]int{0, 1, 2, -1, 3, 4, -1, -1}))
		g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{0, 1, 2, 3, 4}))
	})
}

func TestOpenPreservesExactTypeAndBoardIsolation(t *testing.T) {
	g := NewWithT(t)
	type clue string
	b, other := NewBlackBoard(), NewBlackBoard()
	source := b.Open[clue]()
	defer source.Close()
	g.Expect(b.Post(clue("rejected"))).To(MatchError(ErrSourcesOpen))
	g.Expect(b.Post("ordinary")).To(Succeed())
	g.Expect(b.Post[any](clue("interface"))).To(Succeed())
	g.Expect(other.Post(clue("other board"))).To(Succeed())
	g.Expect(source.Post(clue("accepted"))).To(Succeed())
	g.Expect(b.Query(func(clue) bool { return true })).To(Equal([]clue{"accepted"}))
}

func TestSourcePreservesNilAndZeroFacts(t *testing.T) {
	g := NewWithT(t)
	b := NewBlackBoard()
	values := b.Open[any]()
	g.Expect(values.Post(nil)).To(Succeed())
	g.Expect(values.Post(0)).To(Succeed())
	g.Expect(values.Post(nil)).To(Succeed())
	values.Close()
	pointers := b.Open[*int]()
	g.Expect(pointers.Post(nil)).To(Succeed())
	pointers.Close()
	g.Expect(b.Query(func(any) bool { return true })).To(Equal([]any{nil, 0, nil}))
	g.Expect(b.Query(func(*int) bool { return true })).To(Equal([]*int{nil}))
}

func TestSourceRejectsZeroHandles(t *testing.T) {
	g := NewWithT(t)
	var source Source[int]
	g.Expect(func() { source.Post(1) }).To(Panic())
	g.Expect(func() { source.Close() }).To(Panic())
}

func TestOpenRejectsInvalidBoards(t *testing.T) {
	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			NewWithT(t).Expect(func() { b.Open[int]() }).To(Panic())
		})
	}
}

func TestSourceCopiesCloseOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source, peer := b.Open[int](), b.Open[int]()
		copied := source
		completions := 0
		sub := b.Subscribe(func(int) error { return nil },
			WhenComplete(func() { completions++ }))
		defer sub.Cancel()
		var work sync.WaitGroup
		for range 20 {
			work.Go(func() { copied.Close() })
		}
		work.Wait()
		synctest.Wait()
		g.Expect(completions).To(BeZero())
		g.Expect(peer.Post(1)).To(Succeed())
		g.Expect(b.Post(99)).To(MatchError(ErrSourcesOpen))
		peer.Close()
		synctest.Wait()
		g.Expect(completions).To(Equal(1))
	})
}
func TestSourceConcurrentCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		sources := make([]Source[int], 20)
		for i := range sources {
			sources[i] = b.Open[int]()
			g.Expect(sources[i].Post(i)).To(Succeed())
		}
		var got []int
		completions := 0
		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			return nil
		}, WhenComplete(func() { completions++ }))
		defer sub.Cancel()
		start := make(chan struct{})
		var work sync.WaitGroup
		for _, source := range sources {
			for range 2 {
				work.Go(func() {
					<-start
					source.Close()
				})
			}
		}
		close(start)
		work.Wait()
		synctest.Wait()
		g.Expect(got).To(Equal([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19}))
		g.Expect(completions).To(Equal(1))
		g.Expect(b.Post(20)).To(Succeed())
	})
}

func TestSourcePostRacesOwnClose(t *testing.T) {
	for range 50 {
		synctest.Test(t, func(t *testing.T) {
			g := NewWithT(t)
			b := NewBlackBoard()
			source := b.Open[int]()
			var events []int
			sub := b.Subscribe(func(value int) error {
				events = append(events, value)
				return nil
			}, WhenComplete(func() { events = append(events, -1) }))
			defer sub.Cancel()
			start := make(chan struct{})
			var postError error
			var work sync.WaitGroup
			work.Go(func() {
				<-start
				postError = source.Post(1)
			})
			work.Go(func() {
				<-start
				source.Close()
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
	for _, order := range []string{"open first", "close first", "overlap"} {
		t.Run(order, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()
				old := b.Open[int]()
				var events []int
				sub := b.Subscribe(func(value int) error {
					events = append(events, value)
					return nil
				}, WhenComplete(func() { events = append(events, -1) }))
				defer sub.Cancel()
				start, opened, closed := make(chan struct{}), make(chan struct{}), make(chan struct{})
				var fresh Source[int]
				var work sync.WaitGroup
				work.Go(func() {
					<-start
					if order == "close first" {
						<-closed
					}
					fresh = b.Open[int]()
					close(opened)
				})
				work.Go(func() {
					<-start
					if order == "open first" {
						<-opened
					}
					old.Close()
					close(closed)
				})
				close(start)
				work.Wait()
				old.Close()
				g.Expect(b.Post(99)).To(MatchError(ErrSourcesOpen))
				g.Expect(fresh.Post(1)).To(Succeed())
				fresh.Close()
				synctest.Wait()
				switch order {
				case "open first":
					g.Expect(events).To(Equal([]int{1, -1}))
				case "close first":
					g.Expect(events).To(Equal([]int{-1, 1, -1}))
				default:
					g.Expect(events).To(Or(Equal([]int{1, -1}), Equal([]int{-1, 1, -1})))
				}
			})
		})
	}
}

func TestSourceRegistrationRacesDirectPost(t *testing.T) {
	for _, order := range []string{"post first", "open first", "overlap"} {
		t.Run(order, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()
				var events []int
				sub := b.Subscribe(func(value int) error {
					events = append(events, value)
					return nil
				}, WhenComplete(func() { events = append(events, -1) }))
				defer sub.Cancel()
				start, posted, opened := make(chan struct{}), make(chan struct{}), make(chan struct{})
				var source Source[int]
				var postError error
				var work sync.WaitGroup
				work.Go(func() {
					<-start
					if order == "post first" {
						<-posted
					}
					source = b.Open[int]()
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
				if order == "post first" {
					g.Expect(postError).To(Succeed())
				} else if order == "open first" {
					g.Expect(postError).To(MatchError(ErrSourcesOpen))
				}
				g.Expect(source.Post(2)).To(Succeed())
				source.Close()
				synctest.Wait()
				if postError == nil {
					g.Expect(events).To(Equal([]int{1, 2, -1}))
				} else {
					g.Expect(postError).To(MatchError(ErrSourcesOpen))
					g.Expect(events).To(Equal([]int{2, -1}))
				}
			})
		})
	}
}

func TestSourceClosureRacesDirectPost(t *testing.T) {
	for range 50 {
		synctest.Test(t, func(t *testing.T) {
			g := NewWithT(t)
			b := NewBlackBoard()
			source := b.Open[int]()
			var events []int
			sub := b.Subscribe(func(value int) error {
				events = append(events, value)
				return nil
			}, WhenComplete(func() { events = append(events, -1) }))
			defer sub.Cancel()
			start := make(chan struct{})
			var postError error
			var work sync.WaitGroup
			work.Go(func() {
				<-start
				postError = b.Post(1)
			})
			work.Go(func() {
				<-start
				source.Close()
			})
			close(start)
			work.Wait()
			synctest.Wait()
			if postError == nil {
				g.Expect(events).To(Equal([]int{-1, 1}))
			} else {
				g.Expect(postError).To(MatchError(ErrSourcesOpen))
				g.Expect(events).To(Equal([]int{-1}))
			}
		})
	}
}
