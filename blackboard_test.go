package blackboard

import (
	"slices"
	"sync"
	"testing"

	. "github.com/onsi/gomega"
)

func TestPostRetainsHistory(t *testing.T) {
	g := NewWithT(t)
	b := NewBlackBoard()
	b.Post(3)
	b.Post(3)
	b.Post(5)
	g.Expect(retained[int](b)).To(Equal([]int{3, 3, 5}))
}

func TestPostSeparatesCausesAndExactTypes(t *testing.T) {
	g := NewWithT(t)
	type clue string
	first, second := NewBlackBoard(), NewBlackBoard()
	first.Post("ordinary")
	first.Post(clue("distinct"))
	second.Post("another cause")
	g.Expect(retained[string](first)).To(Equal([]string{"ordinary"}))
	g.Expect(retained[clue](first)).To(Equal([]clue{"distinct"}))
	g.Expect(retained[string](second)).To(Equal([]string{"another cause"}))
}

func TestPostPreservesInterfaceTypesAndNilValues(t *testing.T) {
	g := NewWithT(t)
	type record struct{ name string }
	value := &record{name: "clue"}
	b := NewBlackBoard()
	b.Post[any](value)
	b.Post[any](nil)
	b.Post[*record](nil)
	g.Expect(retained[any](b)).To(Equal([]any{value, nil}))
	g.Expect(retained[*record](b)).To(Equal([]*record{nil}))
}

func TestPostUsesAssignmentSemantics(t *testing.T) {
	g := NewWithT(t)
	b := NewBlackBoard()
	value := []int{1}
	b.Post(value)
	value[0] = 2
	g.Expect(retained[[]int](b)).To(Equal([][]int{{2}}))
}

func TestPostConcurrent(t *testing.T) {
	g := NewWithT(t)
	b := NewBlackBoard()
	var posters sync.WaitGroup
	for i := range 100 {
		posters.Go(func() { b.Post(i) })
	}
	posters.Wait()
	want := make([]int, 100)
	for i := range want {
		want[i] = i
	}
	g.Expect(retained[int](b)).To(ConsistOf(want))
}

func TestPostRejectsInvalidBoards(t *testing.T) {
	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)
			g.Expect(func() { b.Post(1) }).To(Panic())
		})
	}
}

func retained[T any](b *Blackboard) []T {
	h := b.history[T]()
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.entries)
}
