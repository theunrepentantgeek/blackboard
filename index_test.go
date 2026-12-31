package blackboard

import (
	"errors"
	"math"
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

type indexedClue struct {
	ID   string
	Note string
}

func clueID(clue indexedClue) string { return clue.ID }

func TestCreateIndexDoesNotCallKeyFunction(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	g.Expect(b.Post(indexedClue{ID: "a"})).To(Succeed())

	calls := 0
	index := b.CreateIndex(func(clue indexedClue) string {
		calls++

		return clue.ID
	})

	g.Expect(calls).To(BeZero())

	got, ok := index.GetByKey("a")
	g.Expect(ok).To(BeTrue())
	g.Expect(got).To(Equal(indexedClue{ID: "a"}))
	g.Expect(calls).To(Equal(1))
}

func TestCreateIndexRejectsInvalidInputs(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	g.Expect(func() { NewBlackBoard().CreateIndex[int, int](nil) }).To(Panic())

	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)
			called := false

			g.Expect(func() {
				b.CreateIndex(func(int) int {
					called = true

					return 0
				})
			}).To(Panic())
			g.Expect(called).To(BeFalse())
		})
	}
}

func TestInvalidIndexPanics(t *testing.T) {
	t.Parallel()

	for name, index := range map[string]*Index[int, int]{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)
			g.Expect(func() { index.Lookup(1) }).To(Panic())
			g.Expect(func() { index.GetByKey(1) }).To(Panic())
		})
	}
}

func TestIndexPointerCopiesShareCatchUp(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	g.Expect(b.Post(indexedClue{ID: "a"})).To(Succeed())

	calls := 0
	first := b.CreateIndex(func(clue indexedClue) string {
		calls++

		return clue.ID
	})
	second := first
	g.Expect(first.Lookup("a")).To(HaveLen(1))
	g.Expect(second.Lookup("a")).To(HaveLen(1))
	g.Expect(calls).To(Equal(1))
}

func TestIndexesAreIndependent(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	g.Expect(b.Post(indexedClue{ID: "a", Note: "x"})).To(Succeed())
	g.Expect(b.Post(indexedClue{ID: "b", Note: "x"})).To(Succeed())

	byIDCalls, byNoteCalls := 0, 0
	byID := b.CreateIndex(func(clue indexedClue) string {
		byIDCalls++

		return clue.ID
	})
	byNote := b.CreateIndex(func(clue indexedClue) string {
		byNoteCalls++

		return clue.Note
	})

	g.Expect(byID.Lookup("a")).To(Equal([]indexedClue{{ID: "a", Note: "x"}}))
	g.Expect(byID.Lookup("x")).To(BeEmpty())
	g.Expect(byNote.Lookup("x")).To(HaveLen(2))
	g.Expect(byNote.Lookup("a")).To(BeEmpty())
	g.Expect(byIDCalls).To(Equal(2))
	g.Expect(byNoteCalls).To(Equal(2))

	again := b.CreateIndex(clueID)
	g.Expect(again.Lookup("b")).To(HaveLen(1))
	g.Expect(byIDCalls).To(Equal(2))
}

func TestIndexSeparatesExactTypesAndBoards(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	type clue string

	first, second := NewBlackBoard(), NewBlackBoard()
	g.Expect(first.Post("ordinary")).To(Succeed())
	g.Expect(first.Post(clue("ordinary"))).To(Succeed())
	g.Expect(first.Post[any]("ordinary")).To(Succeed())
	g.Expect(second.Post("ordinary")).To(Succeed())
	g.Expect(second.Post("another cause")).To(Succeed())

	identity := func(value string) string { return value }
	g.Expect(first.CreateIndex(identity).Lookup("ordinary")).To(Equal([]string{"ordinary"}))
	g.Expect(first.CreateIndex(identity).Lookup("another cause")).To(BeEmpty())
	g.Expect(first.CreateIndex(func(value clue) clue { return value }).Lookup("ordinary")).To(Equal([]clue{"ordinary"}))
	g.Expect(first.CreateIndex(func(value any) any { return value }).Lookup("ordinary")).To(Equal([]any{"ordinary"}))
	g.Expect(second.CreateIndex(identity).Lookup("another cause")).To(Equal([]string{"another cause"}))
}

func TestIndexLookupPreservesOrderAndDuplicatesAcrossLifetimes(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	source := openTestSource[indexedClue](b)
	g.Expect(source.Post(indexedClue{ID: "a", Note: "1"})).To(Succeed())
	g.Expect(source.Post(indexedClue{ID: "b", Note: "2"})).To(Succeed())
	g.Expect(source.Post(indexedClue{ID: "a", Note: "3"})).To(Succeed())
	source.Complete()

	later := openTestSource[indexedClue](b)
	g.Expect(later.Post(indexedClue{ID: "a", Note: "4"})).To(Succeed())
	later.Complete()

	index := b.CreateIndex(clueID)
	g.Expect(index.Lookup("a")).To(Equal([]indexedClue{
		{ID: "a", Note: "1"}, {ID: "a", Note: "3"}, {ID: "a", Note: "4"},
	}))
	g.Expect(index.Lookup("b")).To(Equal([]indexedClue{{ID: "b", Note: "2"}}))
	g.Expect(index.Lookup("missing")).To(BeEmpty())
}

func TestIndexGetByKeyRequiresExactlyOneMatch(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	g.Expect(b.Post(indexedClue{ID: "one"})).To(Succeed())
	g.Expect(b.Post(indexedClue{ID: "twice"})).To(Succeed())
	g.Expect(b.Post(indexedClue{ID: "twice"})).To(Succeed())
	index := b.CreateIndex(clueID)
	got, ok := index.GetByKey("one")
	g.Expect(ok).To(BeTrue())
	g.Expect(got).To(Equal(indexedClue{ID: "one"}))

	for _, key := range []string{"missing", "twice"} {
		got, ok := index.GetByKey(key)
		g.Expect(ok).To(BeFalse())
		g.Expect(got).To(BeZero())
	}

	g.Expect(index.Lookup("twice")).To(HaveLen(2))
	g.Expect(index.Lookup("missing")).To(BeEmpty())
}

func TestIndexIncludesNilAndZeroFacts(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	g.Expect(b.Post[any](nil)).To(Succeed())
	g.Expect(b.Post[*int](nil)).To(Succeed())
	g.Expect(b.Post(0)).To(Succeed())

	isNil := func(value any) bool { return value == nil }
	anyIndex := b.CreateIndex(isNil)
	g.Expect(anyIndex.Lookup(true)).To(Equal([]any{nil}))

	pointerIndex := b.CreateIndex(func(value *int) bool { return value == nil })
	got, ok := pointerIndex.GetByKey(true)
	g.Expect(ok).To(BeTrue())
	g.Expect(got).To(BeNil())

	zero, ok := b.CreateIndex(func(value int) int { return value }).GetByKey(0)
	g.Expect(ok).To(BeTrue())
	g.Expect(zero).To(BeZero())
}

func TestIndexResultStorageIsIndependent(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	g.Expect(b.Post(indexedClue{ID: "a", Note: "1"})).To(Succeed())
	g.Expect(b.Post(indexedClue{ID: "a", Note: "2"})).To(Succeed())
	index := b.CreateIndex(clueID)
	first := index.Lookup("a")
	second := index.Lookup("a")
	first[0], first[1] = first[1], first[0]
	first[0].Note = "changed"
	first = append(first, indexedClue{ID: "a", Note: "extra"})
	want := []indexedClue{{ID: "a", Note: "1"}, {ID: "a", Note: "2"}}

	g.Expect(first).To(HaveLen(3))
	g.Expect(second).To(Equal(want))
	g.Expect(index.Lookup("a")).To(Equal(want))
	g.Expect(b.Query(func(indexedClue) bool { return true })).To(Equal(want))
}

func TestIndexPreservesShallowReferences(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	type evidence struct {
		ID    string
		Notes *[]string
	}

	notes := []string{"original"}
	b := NewBlackBoard()
	g.Expect(b.Post(evidence{ID: "a", Notes: &notes})).To(Succeed())
	got, ok := b.CreateIndex(func(value evidence) string { return value.ID }).GetByKey("a")
	g.Expect(ok).To(BeTrue())
	g.Expect(got.Notes).To(BeIdenticalTo(&notes))
}

func TestIndexUsesMapKeySemantics(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	g.Expect(b.Post(math.NaN())).To(Succeed())
	g.Expect(b.Post(1.5)).To(Succeed())
	index := b.CreateIndex(func(value float64) float64 { return value })
	g.Expect(index.Lookup(math.NaN())).To(BeEmpty())
	g.Expect(index.Lookup(1.5)).To(Equal([]float64{1.5}))
}

func TestIndexCatchesUpIncrementally(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	var extracted []string

	index := b.CreateIndex(func(clue indexedClue) string {
		extracted = append(extracted, clue.Note)

		return clue.ID
	})
	g.Expect(index.Lookup("a")).To(BeEmpty())
	openTestSource[indexedClue](b).Complete()
	openTestSource[indexedClue](b).Cancel()
	g.Expect(index.Lookup("a")).To(BeEmpty())
	g.Expect(extracted).To(BeEmpty())

	initial := openTestSource[indexedClue](b)
	g.Expect(initial.Post(indexedClue{ID: "a", Note: "1"})).To(Succeed())
	g.Expect(initial.Post(indexedClue{ID: "a", Note: "2"})).To(Succeed())
	initial.Complete()
	g.Expect(index.Lookup("a")).To(HaveLen(2))
	g.Expect(extracted).To(Equal([]string{"1", "2"}))

	source := openTestSource[indexedClue](b)
	g.Expect(source.Post(indexedClue{ID: "a", Note: "3"})).To(Succeed())
	source.Cancel()
	openTestSource[indexedClue](b).Complete()
	later := openTestSource[indexedClue](b)
	g.Expect(later.Post(indexedClue{ID: "a", Note: "2"})).To(Succeed())
	later.Complete()
	g.Expect(index.Lookup("a")).To(Equal([]indexedClue{
		{ID: "a", Note: "1"}, {ID: "a", Note: "2"}, {ID: "a", Note: "3"}, {ID: "a", Note: "2"},
	}))
	g.Expect(extracted).To(Equal([]string{"1", "2", "3", "2"}))

	_, ok := index.GetByKey("a")
	g.Expect(ok).To(BeFalse())
	g.Expect(extracted).To(HaveLen(4))
}

func TestIndexAbsenceIsNotCompletion(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	index := b.CreateIndex(clueID)
	_, ok := index.GetByKey("late")
	g.Expect(ok).To(BeFalse())
	g.Expect(b.Post(indexedClue{ID: "late"})).To(Succeed())

	got, ok := index.GetByKey("late")
	g.Expect(ok).To(BeTrue())
	g.Expect(got).To(Equal(indexedClue{ID: "late"}))
}

func TestIndexKeyFunctionDoesNotHoldHistoryLock(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(indexedClue{ID: "a", Note: "1"})).To(Succeed())
		g.Expect(b.Post(indexedClue{ID: "a", Note: "2"})).To(Succeed())

		var delivered []string

		sub := b.Subscribe(func(clue indexedClue) error {
			delivered = append(delivered, clue.Note)

			return nil
		})
		defer sub.Cancel()

		entered, release := make(chan struct{}), make(chan struct{})
		result := make(chan []indexedClue)

		var extracted []string

		index := b.CreateIndex(func(clue indexedClue) string {
			extracted = append(extracted, clue.Note)
			if clue.Note == "1" {
				close(entered)
				<-release
			}

			return clue.ID
		})
		go func() { result <- index.Lookup("a") }()

		<-entered

		g.Expect(b.Post(indexedClue{ID: "a", Note: "3"})).To(Succeed())
		source := openTestSource[indexedClue](b)
		g.Expect(source.Post(indexedClue{ID: "a", Note: "4"})).To(Succeed())
		source.Complete()
		g.Expect(b.Query(func(indexedClue) bool { return true })).To(HaveLen(4))
		synctest.Wait()
		g.Expect(delivered).To(Equal([]string{"1", "2", "3", "4"}))

		other := b.CreateIndex(clueID)
		g.Expect(other.Lookup("a")).To(HaveLen(4))

		close(release)
		g.Expect(<-result).To(Equal([]indexedClue{{ID: "a", Note: "1"}, {ID: "a", Note: "2"}}))
		g.Expect(index.Lookup("a")).To(HaveLen(4))
		g.Expect(extracted).To(Equal([]string{"1", "2", "3", "4"}))
	})
}

func TestIndexDoesNotWaitForBlockedSubscriber(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		g.Expect(b.Post(indexedClue{ID: "a"})).To(Succeed())

		entered, release := make(chan struct{}), make(chan struct{})

		sub := b.Subscribe(func(indexedClue) error {
			close(entered)
			<-release

			return nil
		})
		defer sub.Cancel()

		<-entered
		g.Expect(b.CreateIndex(clueID).Lookup("a")).To(HaveLen(1))
		close(release)
	})
}

func TestIndexRecoversFromKeyFunctionPanic(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	b := NewBlackBoard()
	for _, note := range []string{"1", "2", "3"} {
		source := openTestSource[indexedClue](b)
		g.Expect(source.Post(indexedClue{ID: "a", Note: note})).To(Succeed())
		source.Complete()
		openTestSource[indexedClue](b).Complete()
	}

	failure := errors.New("key panic")
	fail := true

	var extracted []string

	index := b.CreateIndex(func(clue indexedClue) string {
		extracted = append(extracted, clue.Note)
		if clue.Note == "2" && fail {
			panic(failure)
		}

		return clue.ID
	})

	g.Expect(func() { index.Lookup("a") }).To(PanicWith(failure))
	g.Expect(extracted).To(Equal([]string{"1", "2"}))

	later := openTestSource[indexedClue](b)
	g.Expect(later.Post(indexedClue{ID: "a", Note: "4"})).To(Succeed())
	later.Complete()
	g.Expect(b.Query(func(indexedClue) bool { return true })).To(HaveLen(4))

	fail = false

	g.Expect(index.Lookup("a")).To(Equal([]indexedClue{
		{ID: "a", Note: "1"}, {ID: "a", Note: "2"}, {ID: "a", Note: "3"}, {ID: "a", Note: "4"},
	}))
	g.Expect(extracted).To(Equal([]string{"1", "2", "2", "3", "4"}))
	g.Expect(index.Lookup("a")).To(HaveLen(4))
	g.Expect(extracted).To(Equal([]string{"1", "2", "2", "3", "4"}))
}

func TestIndexRecoversFromMapKeyPanic(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	g.Expect(b.Post[any]("a")).To(Succeed())
	g.Expect(b.Post[any]([]int{1})).To(Succeed())
	index := b.CreateIndex(func(value any) any { return value })

	g.Expect(func() { index.Lookup("a") }).To(Panic())
	g.Expect(func() { index.GetByKey("a") }).To(Panic())
	g.Expect(func() { index.Lookup([]int{1}) }).To(Panic())
	g.Expect(b.Post[any]("b")).To(Succeed())
	g.Expect(b.Query(func(any) bool { return true })).To(HaveLen(3))

	skip := b.CreateIndex(func(value any) any {
		if _, ok := value.([]int); ok {
			return "slice"
		}

		return value
	})
	g.Expect(skip.Lookup("a")).To(Equal([]any{"a"}))
	g.Expect(skip.Lookup("slice")).To(HaveLen(1))
}

func TestIndexConcurrentLookupsAndPosts(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	index := b.CreateIndex(func(value int) int { return value % 4 })

	var work sync.WaitGroup
	for i := range 4 {
		work.Go(func() {
			for j := range 50 {
				_ = b.Post(i*50 + j)
			}
		})
		work.Go(func() {
			for range 50 {
				index.Lookup(i)
				index.GetByKey(i)
			}
		})
	}

	work.Wait()

	for key := range 4 {
		got := index.Lookup(key)
		g.Expect(got).To(HaveLen(50))

		for _, value := range got {
			g.Expect(value % 4).To(Equal(key))
		}
	}
}
