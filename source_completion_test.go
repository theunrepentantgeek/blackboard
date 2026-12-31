package blackboard

import (
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestWhenAllSourcesCompleteSubsetAndReplay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		static, err := b.Open[int]("static")
		g.Expect(err).To(Succeed())
		other, err := b.Open[int]("other")
		g.Expect(err).To(Succeed())
		g.Expect(static.Post(1)).To(Succeed())
		static.Complete()
		g.Expect(other.Post(2)).To(Succeed())

		names := []string{"static", "dynamic", "static"}

		var milestones atomic.Int32

		option := WhenAllSourcesComplete(func() { milestones.Add(1) }, names...)
		names[0] = "changed"

		var firstFacts, secondFacts []int

		first := b.Subscribe(func(value int) error {
			firstFacts = append(firstFacts, value)

			return nil
		}, option)
		defer first.Cancel()

		synctest.Wait()
		g.Expect(milestones.Load()).To(BeZero())

		second := b.Subscribe(func(value int) error {
			secondFacts = append(secondFacts, value)

			return nil
		}, option)
		defer second.Cancel()

		dynamic, err := b.Open[int]("dynamic")
		g.Expect(err).To(Succeed())
		g.Expect(dynamic.Post(3)).To(Succeed())
		dynamic.Complete()
		synctest.Wait()
		g.Expect(milestones.Load()).To(Equal(int32(2)))

		third := b.Subscribe(func(int) error { return nil }, option)
		defer third.Cancel()

		synctest.Wait()
		g.Expect(milestones.Load()).To(Equal(int32(3)))
		g.Expect(other.Post(4)).To(Succeed())
		other.Complete()
		synctest.Wait()
		g.Expect(firstFacts).To(Equal([]int{1, 2, 3, 4}))
		g.Expect(secondFacts).To(Equal(firstFacts))
		g.Expect(milestones.Load()).To(Equal(int32(3)))
	})
}

func TestWhenAllSourcesCompleteWaitsForMissingName(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		first, err := b.Open[int]("first")
		g.Expect(err).To(Succeed())

		called := false

		sub := b.Subscribe(func(int) error { return nil },
			WhenAllSourcesComplete(func() { called = true }, "first", "missing"))
		defer sub.Cancel()

		first.Complete()
		synctest.Wait()
		g.Expect(called).To(BeFalse())
	})
}

func TestWhenAllSourcesCompleteDoesNotCountCanceledSources(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()

		subscribe := func(events *[]string, names ...string) Subscription {
			return b.Subscribe(func(int) error { return nil },
				WhenCancelled(func(name string) { *events = append(*events, "canceled "+name) }),
				WhenAllSourcesComplete(func() { *events = append(*events, "milestone") }, names...))
		}

		var watched, unwatched, replay []string

		waiting := subscribe(&watched, "first", "aborted")
		defer waiting.Cancel()

		success := subscribe(&unwatched, "first", "second")
		defer success.Cancel()

		aborted, err := b.Open[int]("aborted")
		g.Expect(err).To(Succeed())
		first, err := b.Open[int]("first")
		g.Expect(err).To(Succeed())
		second, err := b.Open[int]("second")
		g.Expect(err).To(Succeed())
		aborted.Cancel()
		first.Complete()
		second.Complete()

		late := subscribe(&replay, "first", "aborted")
		defer late.Cancel()

		synctest.Wait()
		g.Expect(watched).To(Equal([]string{"canceled aborted"}))
		g.Expect(replay).To(Equal([]string{"canceled aborted"}))
		g.Expect(unwatched).To(Equal([]string{"canceled aborted", "milestone"}))
	})
}

func TestWhenAllSourcesCompleteRespectsErrorsAndCancellation(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source, err := b.Open[int]("source")
		g.Expect(err).To(Succeed())
		g.Expect(source.Post(1)).To(Succeed())
		source.Complete()

		fail := errors.New("paused")
		called := 0

		sub := b.Subscribe(func(int) error { return fail },
			WhenAllSourcesComplete(func() { called++ }, "source"))
		defer sub.Cancel()

		canceled := b.Subscribe(func(int) error { return fail },
			WhenAllSourcesComplete(func() { called++ }, "source"))

		synctest.Wait()
		g.Expect(sub.Error()).To(MatchError(fail))
		g.Expect(called).To(BeZero())
		canceled.Cancel()
		sub.ClearError()
		synctest.Wait()
		g.Expect(called).To(Equal(1))
	})
}

func TestWhenAllSourcesCompleteValidationAndReplacement(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	g.Expect(func() { WhenAllSourcesComplete(nil, "a") }).To(Panic())
	g.Expect(func() { WhenAllSourcesComplete(func() {}) }).To(Panic())
	g.Expect(func() { WhenAllSourcesComplete(func() {}, "") }).To(Panic())

	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source, err := b.Open[int]("a")
		g.Expect(err).To(Succeed())

		var first, last atomic.Int32

		sub := b.Subscribe(func(int) error { return nil },
			WhenAllSourcesComplete(func() { first.Add(1) }, "a"),
			WhenComplete(func(string) { last.Add(1) }))
		defer sub.Cancel()

		other := b.Subscribe(func(int) error { return nil },
			WhenComplete(func(string) { first.Add(1) }),
			WhenAllSourcesComplete(func() { last.Add(1) }, "a"))
		defer other.Cancel()

		source.Complete()
		synctest.Wait()
		g.Expect(first.Load()).To(BeZero())
		g.Expect(last.Load()).To(Equal(int32(2)))
	})
}
