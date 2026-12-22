package blackboard

import (
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestWhenSourcesCompleteSubsetAndReplay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		static, err := b.Open[int]("static")
		g.Expect(err).To(Succeed())
		other, err := b.Open[int]("other")
		g.Expect(err).To(Succeed())
		g.Expect(static.Post(1)).To(Succeed())
		static.Close()
		g.Expect(other.Post(2)).To(Succeed())

		names := []string{"static", "dynamic", "static"}
		var milestones atomic.Int32
		option := WhenSourcesComplete(func() { milestones.Add(1) }, names...)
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
		dynamic.Close()
		synctest.Wait()
		g.Expect(milestones.Load()).To(Equal(int32(2)))
		third := b.Subscribe(func(int) error { return nil }, option)
		defer third.Cancel()
		synctest.Wait()
		g.Expect(milestones.Load()).To(Equal(int32(3)))
		g.Expect(other.Post(4)).To(Succeed())
		other.Close()
		synctest.Wait()
		g.Expect(firstFacts).To(Equal([]int{1, 2, 3, 4}))
		g.Expect(secondFacts).To(Equal(firstFacts))
		g.Expect(milestones.Load()).To(Equal(int32(3)))
	})
}

func TestWhenSourcesCompleteWaitsForMissingName(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		first, err := b.Open[int]("first")
		g.Expect(err).To(Succeed())
		called := false
		sub := b.Subscribe(func(int) error { return nil },
			WhenSourcesComplete(func() { called = true }, "first", "missing"))
		defer sub.Cancel()
		first.Close()
		synctest.Wait()
		g.Expect(called).To(BeFalse())
	})
}

func TestWhenSourcesCompleteRespectsErrorsAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source, err := b.Open[int]("source")
		g.Expect(err).To(Succeed())
		g.Expect(source.Post(1)).To(Succeed())
		source.Close()
		fail := errors.New("paused")
		called := 0
		sub := b.Subscribe(func(int) error { return fail },
			WhenSourcesComplete(func() { called++ }, "source"))
		defer sub.Cancel()
		canceled := b.Subscribe(func(int) error { return fail },
			WhenSourcesComplete(func() { called++ }, "source"))
		synctest.Wait()
		g.Expect(sub.Error()).To(MatchError(fail))
		g.Expect(called).To(BeZero())
		canceled.Cancel()
		sub.ClearError()
		synctest.Wait()
		g.Expect(called).To(Equal(1))
	})
}

func TestWhenSourcesCompleteValidationAndReplacement(t *testing.T) {
	g := NewWithT(t)
	g.Expect(func() { WhenSourcesComplete(nil, "a") }).To(Panic())
	g.Expect(func() { WhenSourcesComplete(func() {}) }).To(Panic())
	g.Expect(func() { WhenSourcesComplete(func() {}, "") }).To(Panic())

	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source, err := b.Open[int]("a")
		g.Expect(err).To(Succeed())
		var first, last atomic.Int32
		sub := b.Subscribe(func(int) error { return nil },
			WhenSourcesComplete(func() { first.Add(1) }, "a"),
			WhenComplete(func(string) { last.Add(1) }))
		defer sub.Cancel()
		other := b.Subscribe(func(int) error { return nil },
			WhenComplete(func(string) { first.Add(1) }),
			WhenSourcesComplete(func() { last.Add(1) }, "a"))
		defer other.Cancel()
		source.Close()
		synctest.Wait()
		g.Expect(first.Load()).To(BeZero())
		g.Expect(last.Load()).To(Equal(int32(2)))
	})
}
