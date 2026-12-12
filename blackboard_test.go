package blackboard

import (
	"reflect"
	"slices"
	"sync"
	"testing"
)

func TestPostRetainsHistory(t *testing.T) {
	b := NewBlackBoard()
	b.Post(3)
	b.Post(3)
	b.Post(5)
	if got := retained[int](b); !slices.Equal(got, []int{3, 3, 5}) {
		t.Fatalf("retained messages = %v, want [3 3 5]", got)
	}
}

func TestPostSeparatesCausesAndExactTypes(t *testing.T) {
	type clue string
	first, second := NewBlackBoard(), NewBlackBoard()
	first.Post("ordinary")
	first.Post(clue("distinct"))
	second.Post("another cause")
	if got := retained[string](first); !slices.Equal(got, []string{"ordinary"}) {
		t.Fatalf("first board strings = %v", got)
	}
	if got := retained[clue](first); !slices.Equal(got, []clue{"distinct"}) {
		t.Fatalf("defined-type messages = %v", got)
	}
	if got := retained[string](second); !slices.Equal(got, []string{"another cause"}) {
		t.Fatalf("second board strings = %v", got)
	}
}

func TestPostPreservesInterfaceTypesAndNilValues(t *testing.T) {
	type record struct{ name string }
	value := &record{name: "clue"}
	b := NewBlackBoard()
	b.Post[any](value)
	b.Post[any](nil)
	b.Post[*record](nil)
	if got := retained[any](b); !reflect.DeepEqual(got, []any{value, nil}) {
		t.Fatalf("interface history = %#v", got)
	}
	if got := retained[*record](b); !reflect.DeepEqual(got, []*record{nil}) {
		t.Fatalf("pointer history = %#v", got)
	}
}

func TestPostUsesAssignmentSemantics(t *testing.T) {
	b := NewBlackBoard()
	value := []int{1}
	b.Post(value)
	value[0] = 2
	if got := retained[[]int](b); !reflect.DeepEqual(got, [][]int{{2}}) {
		t.Fatalf("reference-valued history = %v, want [[2]]", got)
	}
}

func TestPostConcurrent(t *testing.T) {
	b := NewBlackBoard()
	var posters sync.WaitGroup
	for i := range 100 {
		posters.Go(func() { b.Post(i) })
	}
	posters.Wait()
	got := retained[int](b)
	slices.Sort(got)
	want := make([]int, 100)
	for i := range want {
		want[i] = i
	}
	if !slices.Equal(got, want) {
		t.Fatalf("concurrent contributions = %v, want each value 0..99 once", got)
	}
}

func TestPostRejectsInvalidBoards(t *testing.T) {
	for name, b := range map[string]*Blackboard{"nil": nil, "zero": {}} {
		t.Run(name, func(t *testing.T) {
			mustPanic(t, func() { b.Post(1) })
		})
	}
}

func retained[T any](b *Blackboard) []T {
	h := b.history[T]()
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.entries)
}

func mustPanic(t *testing.T, operation func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("operation did not panic")
		}
	}()
	operation()
}
