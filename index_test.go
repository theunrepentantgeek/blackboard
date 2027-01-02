package blackboard

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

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
	b.Post(indexedClue{ID: "a"})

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
	b.Post(indexedClue{ID: "a"})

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
	b.Post(indexedClue{ID: "a", Note: "x"})
	b.Post(indexedClue{ID: "b", Note: "x"})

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
	first.Post("ordinary")
	first.Post(clue("ordinary"))
	first.Post[any]("ordinary")
	second.Post("ordinary")
	second.Post("another cause")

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
	source.Post(indexedClue{ID: "a", Note: "1"})
	source.Post(indexedClue{ID: "b", Note: "2"})
	source.Post(indexedClue{ID: "a", Note: "3"})
	source.Complete()

	later := openTestSource[indexedClue](b)
	later.Post(indexedClue{ID: "a", Note: "4"})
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
	b.Post(indexedClue{ID: "one"})
	b.Post(indexedClue{ID: "twice"})
	b.Post(indexedClue{ID: "twice"})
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

//nolint:paralleltest // Allocation counts must exclude parallel tests.
func TestIndexGetByKeyDoesNotCopyDuplicateMatches(t *testing.T) {
	g := NewWithT(t)
	b := NewBlackBoard()

	for range 100 {
		b.Post(1)
	}

	index := b.CreateIndex(func(value int) int { return value })
	_, ok := index.GetByKey(1)
	g.Expect(ok).To(BeFalse())

	allocations := testing.AllocsPerRun(10, func() {
		_, found := index.GetByKey(1)
		if found {
			t.Fatal("duplicate key unexpectedly returned a fact")
		}
	})
	g.Expect(allocations).To(BeZero())
}

func TestIndexIncludesNilAndZeroFacts(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	b.Post[any](nil)
	b.Post[*int](nil)
	b.Post(0)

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
	b.Post(indexedClue{ID: "a", Note: "1"})
	b.Post(indexedClue{ID: "a", Note: "2"})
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
	b.Post(evidence{ID: "a", Notes: &notes})
	got, ok := b.CreateIndex(func(value evidence) string { return value.ID }).GetByKey("a")
	g.Expect(ok).To(BeTrue())
	g.Expect(got.Notes).To(BeIdenticalTo(&notes))
}

func TestIndexUsesMapKeySemantics(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	b.Post(math.NaN())
	b.Post(1.5)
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
	initial.Post(indexedClue{ID: "a", Note: "1"})
	initial.Post(indexedClue{ID: "a", Note: "2"})
	initial.Complete()
	g.Expect(index.Lookup("a")).To(HaveLen(2))
	g.Expect(extracted).To(Equal([]string{"1", "2"}))

	source := openTestSource[indexedClue](b)
	source.Post(indexedClue{ID: "a", Note: "3"})
	source.Cancel()
	openTestSource[indexedClue](b).Complete()
	later := openTestSource[indexedClue](b)
	later.Post(indexedClue{ID: "a", Note: "2"})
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
	b.Post(indexedClue{ID: "late"})

	got, ok := index.GetByKey("late")
	g.Expect(ok).To(BeTrue())
	g.Expect(got).To(Equal(indexedClue{ID: "late"}))
}

func TestIndexKeyFunctionDoesNotHoldHistoryLock(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		b.Post(indexedClue{ID: "a", Note: "1"})
		b.Post(indexedClue{ID: "a", Note: "2"})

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

		b.Post(indexedClue{ID: "a", Note: "3"})
		source := openTestSource[indexedClue](b)
		source.Post(indexedClue{ID: "a", Note: "4"})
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

func TestConcurrentIndexesCanConsultEachOther(t *testing.T) {
	t.Parallel()

	if runIsolatedIndexTest(t) {
		return
	}

	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		b.Post(indexedClue{ID: "a", Note: "x"})

		byIDEntered, byNoteEntered := make(chan struct{}), make(chan struct{})

		var byIDStarted, byNoteStarted atomic.Bool

		var byID, byNote *Index[indexedClue, string]

		byID = b.CreateIndex(func(clue indexedClue) string {
			if byIDStarted.CompareAndSwap(false, true) {
				close(byIDEntered)
				<-byNoteEntered
				byNote.Lookup("x")
			}

			return clue.ID
		})
		byNote = b.CreateIndex(func(clue indexedClue) string {
			if byNoteStarted.CompareAndSwap(false, true) {
				close(byNoteEntered)
				<-byIDEntered
				byID.Lookup("a")
			}

			return clue.Note
		})

		ids, notes := make(chan []indexedClue, 1), make(chan []indexedClue, 1)
		go func() { ids <- byID.Lookup("a") }()
		go func() { notes <- byNote.Lookup("x") }()

		synctest.Wait()

		select {
		case got := <-ids:
			g.Expect(got).To(Equal([]indexedClue{{ID: "a", Note: "x"}}))
		default:
			t.Error("ID lookup did not complete")
		}

		select {
		case got := <-notes:
			g.Expect(got).To(Equal([]indexedClue{{ID: "a", Note: "x"}}))
		default:
			t.Error("note lookup did not complete")
		}
	})
}

func TestIndexConcurrentCatchUpReusesCommittedFacts(t *testing.T) {
	t.Parallel()

	if runIsolatedIndexTest(t) {
		return
	}

	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source := openTestSource[indexedClue](b)
		source.Post(indexedClue{ID: "a", Note: "first"})
		source.Complete()

		later := openTestSource[indexedClue](b)
		later.Post(indexedClue{ID: "a", Note: "first"})
		later.Cancel()

		entered, release := make(chan struct{}), make(chan struct{})

		var calls atomic.Int32

		index := b.CreateIndex(func(clue indexedClue) string {
			if calls.Add(1) == 1 {
				close(entered)
				<-release
			}

			return clue.ID
		})

		first, second := make(chan []indexedClue, 1), make(chan []indexedClue, 1)
		go func() { first <- index.Lookup("a") }()

		<-entered

		go func() { second <- index.Lookup("a") }()

		synctest.Wait()

		want := []indexedClue{{ID: "a", Note: "first"}, {ID: "a", Note: "first"}}
		g.Expect(<-second).To(Equal(want))
		close(release)
		g.Expect(<-first).To(Equal(want))
		g.Expect(index.Lookup("a")).To(Equal(want))
		g.Expect(calls.Load()).To(Equal(int32(3)))
	})
}

func runIsolatedIndexTest(t *testing.T) bool {
	t.Helper()

	const childEnv = "BLACKBOARD_INDEX_TEST_CHILD"
	if os.Getenv(childEnv) == t.Name() {
		return false
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	//nolint:gosec // Re-executes this test binary with its own test name.
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.timeout=0")
	cmd.Env = append(os.Environ(), childEnv+"="+t.Name())

	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("index lookup did not complete before timeout: %s", output)
	}

	if err != nil {
		t.Fatalf("isolated index test failed: %v\n%s", err, output)
	}

	return true
}

func TestIndexEarlierSnapshotExcludesLaterCommittedMatches(t *testing.T) {
	t.Parallel()

	for _, useGetByKey := range []bool{false, true} {
		name := "Lookup"
		if useGetByKey {
			name = "GetByKey"
		}

		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				g := NewWithT(t)
				b := NewBlackBoard()
				b.Post(indexedClue{ID: "a", Note: "first"})

				entered, release := make(chan struct{}), make(chan struct{})

				var calls atomic.Int32

				index := b.CreateIndex(func(clue indexedClue) string {
					if calls.Add(1) == 1 {
						close(entered)
						<-release
					}

					return clue.ID
				})

				type result struct {
					matches []indexedClue
					ok      bool
				}

				earlier := make(chan result, 1)

				go func() {
					if useGetByKey {
						fact, ok := index.GetByKey("a")
						earlier <- result{matches: []indexedClue{fact}, ok: ok}
					} else {
						earlier <- result{matches: index.Lookup("a")}
					}
				}()

				<-entered
				b.Post(indexedClue{ID: "a", Note: "later"})
				g.Expect(index.Lookup("a")).To(Equal([]indexedClue{
					{ID: "a", Note: "first"}, {ID: "a", Note: "later"},
				}))
				_, ok := index.GetByKey("a")
				g.Expect(ok).To(BeFalse())
				close(release)

				got := <-earlier
				g.Expect(got.matches).To(Equal([]indexedClue{{ID: "a", Note: "first"}}))

				if useGetByKey {
					g.Expect(got.ok).To(BeTrue())
				}
			})
		})
	}
}

func TestIndexDoesNotWaitForBlockedSubscriber(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		b.Post(indexedClue{ID: "a"})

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
		source.Post(indexedClue{ID: "a", Note: note})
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
	later.Post(indexedClue{ID: "a", Note: "4"})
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

func TestIndexConcurrentCommitSurvivesKeyFunctionPanic(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		b.Post(indexedClue{ID: "a", Note: "first"})

		entered, release := make(chan struct{}), make(chan struct{})
		failure := errors.New("key panic")

		var calls atomic.Int32

		index := b.CreateIndex(func(clue indexedClue) string {
			if calls.Add(1) == 1 {
				close(entered)
				<-release
				panic(failure)
			}

			return clue.ID
		})

		panicked := make(chan any, 1)

		go func() {
			defer func() { panicked <- recover() }()

			index.Lookup("a")
		}()

		<-entered

		want := []indexedClue{{ID: "a", Note: "first"}}
		g.Expect(index.Lookup("a")).To(Equal(want))
		close(release)

		g.Expect(<-panicked).To(Equal(failure))
		g.Expect(index.Lookup("a")).To(Equal(want))
		g.Expect(calls.Load()).To(Equal(int32(2)))
	})
}

func TestIndexRecoversFromMapKeyPanic(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	b.Post[any]("a")
	b.Post[any]([]int{1})
	index := b.CreateIndex(func(value any) any { return value })

	g.Expect(func() { index.Lookup("a") }).To(Panic())
	g.Expect(func() { index.GetByKey("a") }).To(Panic())
	g.Expect(func() { index.Lookup([]int{1}) }).To(Panic())
	b.Post[any]("b")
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
				b.Post(i*50 + j)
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
