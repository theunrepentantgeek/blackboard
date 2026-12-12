package blackboard

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestCompleteRejectsLaterPosts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(1)).To(Succeed())
		sub, got := capture[int](b)
		defer sub.Cancel()
		b.Complete[int]()
		b.Complete[int]()
		g.Expect(errors.Is(b.Post(2), ErrTypeComplete)).To(BeTrue())
		late, replay := capture[int](b)
		defer late.Cancel()
		synctest.Wait()
		g.Expect(*got).To(Equal([]int{1}))
		g.Expect(*replay).To(Equal([]int{1}))
	})
}

func TestCompleteEmptyTypeAndRepeatedCalls(t *testing.T) {
	g := NewWithT(t)
	b := NewBlackBoard()
	b.Complete[int]()
	var callers sync.WaitGroup
	for range 20 {
		callers.Go(func() { b.Complete[int]() })
	}
	callers.Wait()
	g.Expect(errors.Is(b.Post(1), ErrTypeComplete)).To(BeTrue())
	g.Expect(retained[int](b)).To(BeEmpty())
}

func TestCompletePreservesExactTypeAndBoardIsolation(t *testing.T) {
	type clue string
	tests := map[string]func(*Blackboard) (error, error){
		"defined type": func(b *Blackboard) (error, error) {
			b.Complete[clue]()
			return b.Post(clue("sealed")), b.Post("open")
		},
		"interface type": func(b *Blackboard) (error, error) {
			b.Complete[any]()
			value := new(int)
			return b.Post[any](value), b.Post(value)
		},
		"another board": func(b *Blackboard) (error, error) {
			b.Complete[int]()
			return b.Post(1), NewBlackBoard().Post(1)
		},
	}
	for name, exercise := range tests {
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)
			rejected, accepted := exercise(NewBlackBoard())
			g.Expect(errors.Is(rejected, ErrTypeComplete)).To(BeTrue())
			g.Expect(accepted).To(Succeed())
		})
	}
}

func TestCompleteRejectsInvalidBoards(t *testing.T) {
	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)
			g.Expect(func() { b.Complete[int]() }).To(Panic())
		})
	}
}
