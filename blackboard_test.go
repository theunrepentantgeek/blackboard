package blackboard

import (
	"sync"
	"testing"

	. "github.com/onsi/gomega"
)

func TestPostRetainsHistory(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	b.Post(3)
	b.Post(3)
	b.Post(5)
	g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{3, 3, 5}))
}

func TestPostSeparatesCausesAndExactTypes(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	type clue string

	first, second := NewBlackBoard(), NewBlackBoard()
	first.Post("ordinary")
	first.Post(clue("distinct"))
	second.Post("another cause")
	g.Expect(first.Query(func(string) bool { return true })).To(Equal([]string{"ordinary"}))
	g.Expect(first.Query(func(clue) bool { return true })).To(Equal([]clue{"distinct"}))
	g.Expect(second.Query(func(string) bool { return true })).To(Equal([]string{"another cause"}))
}

func TestPostPreservesInterfaceTypesAndNilValues(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	type record struct{ name string }

	value := &record{name: "clue"}
	b := NewBlackBoard()
	b.Post[any](value)
	b.Post[any](nil)
	b.Post[*record](nil)
	g.Expect(b.Query(func(any) bool { return true })).To(Equal([]any{value, nil}))
	g.Expect(b.Query(func(*record) bool { return true })).To(Equal([]*record{nil}))
}

func TestPostUsesAssignmentSemantics(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	value := []int{1}
	b.Post(value)
	value[0] = 2

	g.Expect(b.Query(func([]int) bool { return true })).To(Equal([][]int{{2}}))
}

func TestPostConcurrent(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	var posters sync.WaitGroup

	want := make([]int, 100)
	for i := range want {
		want[i] = i

		posters.Go(func() { b.Post(i) })
	}

	posters.Wait()
	g.Expect(b.Query(func(int) bool { return true })).To(ConsistOf(want))
}

func TestPostRejectsInvalidBoards(t *testing.T) {
	t.Parallel()

	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)
			g.Expect(func() { b.Post(1) }).To(Panic())
		})
	}
}
