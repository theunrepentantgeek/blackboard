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
	g.Expect(b.Post(3)).To(Succeed())
	g.Expect(b.Post(3)).To(Succeed())
	g.Expect(b.Post(5)).To(Succeed())
	g.Expect(b.Query(func(int) bool { return true })).To(Equal([]int{3, 3, 5}))
}

func TestPostSeparatesCausesAndExactTypes(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	type clue string

	first, second := NewBlackBoard(), NewBlackBoard()
	g.Expect(first.Post("ordinary")).To(Succeed())
	g.Expect(first.Post(clue("distinct"))).To(Succeed())
	g.Expect(second.Post("another cause")).To(Succeed())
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
	g.Expect(b.Post[any](value)).To(Succeed())
	g.Expect(b.Post[any](nil)).To(Succeed())
	g.Expect(b.Post[*record](nil)).To(Succeed())
	g.Expect(b.Query(func(any) bool { return true })).To(Equal([]any{value, nil}))
	g.Expect(b.Query(func(*record) bool { return true })).To(Equal([]*record{nil}))
}

func TestPostUsesAssignmentSemantics(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	value := []int{1}
	g.Expect(b.Post(value)).To(Succeed())
	value[0] = 2

	g.Expect(b.Query(func([]int) bool { return true })).To(Equal([][]int{{2}}))
}

func TestPostConcurrent(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	var posters sync.WaitGroup

	postErrors := make([]error, 100)
	for i := range postErrors {
		posters.Go(func() { postErrors[i] = b.Post(i) })
	}

	posters.Wait()
	g.Expect(postErrors).To(HaveEach(Succeed()))

	want := make([]int, 100)
	for i := range want {
		want[i] = i
	}

	g.Expect(b.Query(func(int) bool { return true })).To(ConsistOf(want))
}

func TestPostRejectsInvalidBoards(t *testing.T) {
	t.Parallel()

	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)
			g.Expect(func() { _ = b.Post(1) }).To(Panic())
		})
	}
}
