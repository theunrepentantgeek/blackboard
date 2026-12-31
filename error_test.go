package blackboard

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestOnErrorCanContinueAfterRepeatedFailures(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		failures := []error{errors.New("first"), errors.New("second")}

		var (
			got     []int
			handled []error
		)

		handleSubscription := func(value int) error {
			got = append(got, value)
			if value < len(failures) {
				return failures[value]
			}

			return nil
		}
		handleError := func(err error) ErrorResult {
			handled = append(handled, err)

			return ContinueSubscription
		}

		sub := b.Subscribe(handleSubscription, OnError(handleError))
		defer sub.Cancel()

		for value := range 3 {
			g.Expect(b.Post(value)).To(Succeed())
		}

		synctest.Wait()
		g.Expect(handled).To(HaveExactElements(BeIdenticalTo(failures[0]), BeIdenticalTo(failures[1])))
		g.Expect(got).To(Equal([]int{0, 1, 2}))
		g.Expect(sub.Error()).To(Succeed())
	})
}

func TestOnErrorCanPauseProcessing(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		failure := errors.New("cannot process clue")

		var (
			got     []int
			handled []error
		)

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				return failure
			}

			return nil
		}, OnError(func(err error) ErrorResult {
			handled = append(handled, err)

			return PauseSubscription
		}))
		defer sub.Cancel()

		g.Expect(b.Post(1)).To(Succeed())
		g.Expect(b.Post(2)).To(Succeed())
		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(failure))
		g.Expect(got).To(Equal([]int{1}))
		sub.ClearError()
		synctest.Wait()
		g.Expect(sub.Error()).To(Succeed())
		g.Expect(got).To(Equal([]int{1, 2}))
		g.Expect(handled).To(HaveExactElements(BeIdenticalTo(failure)))
	})
}

func TestOnErrorWorkerPanics(t *testing.T) {
	t.Parallel()

	const childCase = "BLACKBOARD_TEST_ERROR_HANDLER_PANIC"

	tests := map[string]struct {
		handler func(error) ErrorResult
		want    string
	}{
		"invalid_result": {
			handler: func(error) ErrorResult { return "Retry" },
			want:    "Retry",
		},
		"handler_panic": {
			handler: func(error) ErrorResult { panic("error handler panicked") },
			want:    "error handler panicked",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if os.Getenv(childCase) == name {
				synctest.Test(t, func(t *testing.T) {
					b := NewBlackBoard()

					sub := b.Subscribe(func(int) error { return errors.New("fact callback failed") },
						OnError(tc.handler))
					defer sub.Cancel()

					NewWithT(t).Expect(b.Post(1)).To(Succeed())
					synctest.Wait()
				})

				return
			}

			output := runPanicTest(t, "^TestOnErrorWorkerPanics$/^"+name+"$", childCase+"="+name)
			NewWithT(t).Expect(output).To(And(ContainSubstring("panic: "), ContainSubstring(tc.want)))
		})
	}
}

func TestAfterCancelationWorkerPanics(t *testing.T) {
	t.Parallel()

	const (
		childCase              = "BLACKBOARD_TEST_CANCELATION_PANIC"
		unexpectedNotification = "notification ran during abnormal exit"
	)

	for _, name := range []string{"processing", "notification"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if os.Getenv(childCase) == name {
				synctest.Test(t, func(t *testing.T) {
					g := NewWithT(t)
					b := NewBlackBoard()
					entered, release := make(chan struct{}), make(chan struct{})

					sub := b.Subscribe(func(int) error {
						close(entered)
						<-release
						panic("processing panic")
					}, AfterCancelation(func() {
						if name == "notification" {
							panic("notification panic")
						}

						fmt.Println(unexpectedNotification)
					}))
					if name == "processing" {
						g.Expect(b.Post(1)).To(Succeed())
						<-entered
					}

					sub.Cancel()
					close(release)
					synctest.Wait()
				})

				return
			}

			output := runPanicTest(t, "^TestAfterCancelationWorkerPanics$/^"+name+"$", childCase+"="+name)
			g := NewWithT(t)
			g.Expect(output).To(ContainSubstring("panic: " + name + " panic"))
			g.Expect(output).NotTo(ContainSubstring(unexpectedNotification))
		})
	}
}

func runPanicTest(t *testing.T, run, childEnv string) string {
	t.Helper()

	//nolint:gosec // G204: This re-executes the test binary with an in-code subtest selector.
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run="+run, "-test.timeout=5s")

	cmd.Env = append(os.Environ(), childEnv)
	output, err := cmd.CombinedOutput()

	var exit *exec.ExitError

	g := NewWithT(t)
	g.Expect(errors.As(err, &exit)).To(BeTrue(), "expected the worker to panic: %s", output)
	g.Expect(exit.ExitCode()).To(Equal(2), "%s", output)

	return string(output)
}

func TestPendingHandlerFailureCannotBeSeenOrCleared(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		source := openTestSource[int](b)
		ready, entered, release := make(chan struct{}), make(chan struct{}), make(chan struct{})

		releaseHandler := sync.OnceFunc(func() { close(release) })
		defer releaseHandler()

		failure := errors.New("pending failure")

		var (
			examined, got     []int
			reportedInHandler error
		)

		completions := 0

		var sub Subscription

		sub = b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				return failure
			}

			return nil
		}, OnError(func(error) ErrorResult {
			<-ready

			reportedInHandler = sub.Error()
			sub.ClearError()
			close(entered)
			<-release

			return PauseSubscription
		}), WithFilter(func(value int) bool {
			examined = append(examined, value)

			return true
		}), WhenComplete(func(_ string) { completions++ }))
		defer sub.Cancel()

		close(ready)
		g.Expect(source.Post(1)).To(Succeed())
		synctest.Wait()
		g.Expect(entered).To(BeClosed())
		g.Expect(reportedInHandler).To(Succeed())
		g.Expect(sub.Error()).To(Succeed())
		sub.ClearError()
		g.Expect(source.Post(2)).To(Succeed())
		source.Complete()
		synctest.Wait()
		g.Expect(examined).To(Equal([]int{1}))
		g.Expect(got).To(Equal([]int{1}))
		g.Expect(completions).To(BeZero())

		releaseHandler()
		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(failure))
		g.Expect(examined).To(Equal([]int{1}))
		g.Expect(got).To(Equal([]int{1}))
		g.Expect(completions).To(BeZero())
		sub.ClearError()
		synctest.Wait()
		g.Expect(examined).To(Equal([]int{1, 2}))
		g.Expect(got).To(Equal([]int{1, 2}))
		g.Expect(completions).To(Equal(1))
	})
}

func TestCancellationStillLetsErrorHandlerDecide(t *testing.T) {
	t.Parallel()

	phases := []string{"before_handler", "from_callback", "during_handler", "from_handler"}
	for _, phase := range phases {
		for _, decision := range []ErrorResult{PauseSubscription, ContinueSubscription} {
			t.Run(phase+"/"+string(decision), func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) {
					testCancelationDuringErrorHandling(t, phase, decision)
				})
			})
		}
	}
}

func testCancelationDuringErrorHandling(t *testing.T, phase string, decision ErrorResult) {
	t.Helper()
	g := NewWithT(t)
	b := NewBlackBoard()
	source := openTestSource[int](b)
	failure := errors.New("admitted fact failed")
	ready, canceled := make(chan struct{}), make(chan struct{})
	callbackRelease, handlerRelease := make(chan struct{}), make(chan struct{})
	finishCallback := sync.OnceFunc(func() { close(callbackRelease) })
	finishHandler := sync.OnceFunc(func() { close(handlerRelease) })

	defer finishCallback()
	defer finishHandler()

	var (
		got      []int
		handled  []error
		shutdown []error
		sub      Subscription
	)

	completions := 0
	cancel := func() {
		sub.Cancel()
		close(canceled)
	}

	sub = b.Subscribe(func(value int) error {
		got = append(got, value)
		if value != 1 {
			return nil
		}

		<-ready

		if phase == "from_callback" {
			cancel()
		}

		<-callbackRelease

		return failure
	}, OnError(func(err error) ErrorResult {
		handled = append(handled, err)

		if phase == "from_handler" {
			cancel()
		}

		<-handlerRelease

		return decision
	}), WhenComplete(func(_ string) { completions++ }), AfterCancelation(func() {
		shutdown = append(shutdown, sub.Error())
	}))
	defer sub.Cancel()

	close(ready)
	g.Expect(source.Post(1)).To(Succeed())
	g.Expect(source.Post(2)).To(Succeed())
	source.Complete()
	synctest.Wait()
	g.Expect(got).To(Equal([]int{1}))
	g.Expect(handled).To(BeEmpty())

	if phase == "before_handler" {
		go cancel()

		synctest.Wait()
	}

	if phase == "before_handler" || phase == "from_callback" {
		g.Expect(canceled).To(BeClosed())
	}

	finishCallback()
	synctest.Wait()
	g.Expect(handled).To(HaveExactElements(BeIdenticalTo(failure)))

	if phase == "during_handler" {
		go cancel()

		synctest.Wait()
	}

	g.Expect(canceled).To(BeClosed())
	g.Expect(shutdown).To(BeEmpty())

	finishHandler()
	synctest.Wait()
	sub.ClearError()
	expectCancelationError(t, sub.Error(), shutdown, decision, failure)
	g.Expect(handled).To(HaveExactElements(BeIdenticalTo(failure)))
	g.Expect(got).To(Equal([]int{1}))
	g.Expect(completions).To(BeZero())
}

func expectCancelationError(t *testing.T, stored error, shutdown []error, decision ErrorResult, failure error) {
	t.Helper()

	matcher := BeNil()
	if decision == PauseSubscription {
		matcher = BeIdenticalTo(failure)
	}

	g := NewWithT(t)
	g.Expect(stored).To(matcher)
	g.Expect(shutdown).To(HaveExactElements(matcher))
}

func TestClearErrorResumesAfterFailedEntryWithoutNewPost(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		failure := errors.New("cannot process clue")

		var examined, got []int

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				return failure
			}

			return nil
		}, WithFilter(func(value int) bool {
			examined = append(examined, value)

			return true
		}))
		defer sub.Cancel()

		g.Expect(b.Post(1)).To(Succeed())
		g.Expect(b.Post(2)).To(Succeed())
		synctest.Wait()
		g.Expect(b.Post(3)).To(Succeed())

		peer, peerValues := capture[int](b)
		defer peer.Cancel()

		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(failure))
		g.Expect(got).To(Equal([]int{1}))
		g.Expect(examined).To(Equal([]int{1}))
		g.Expect(*peerValues).To(Equal([]int{1, 2, 3}))
		sub.ClearError()
		synctest.Wait()
		g.Expect(sub.Error()).To(Succeed())
		g.Expect(got).To(Equal([]int{1, 2, 3}))
		g.Expect(examined).To(Equal([]int{1, 2, 3}))
	})
}

func TestClearDuringCallbackDoesNotPreclearFailure(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		entered, release := make(chan struct{}), make(chan struct{})
		failure := errors.New("later failure")

		var (
			got []int
			sub Subscription
		)

		sub = b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				sub.ClearError()
				close(entered)
				<-release

				return failure
			}

			return nil
		})
		defer sub.Cancel()

		sub.ClearError()
		g.Expect(b.Post(1)).To(Succeed())
		<-entered
		sub.ClearError()
		g.Expect(b.Post(2)).To(Succeed())
		close(release)
		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(failure))
		g.Expect(got).To(Equal([]int{1}))
		sub.ClearError()
		synctest.Wait()
		g.Expect(sub.Error()).To(Succeed())
		g.Expect(got).To(Equal([]int{1, 2}))
	})
}

func TestRepeatedErrorsRemainObservableAfterCancellation(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		first, second := errors.New("first"), errors.New("second")

		var got []int

		notified := make(chan struct{})

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)
			if value == 1 {
				return first
			}

			return second
		}, AfterCancelation(func() { close(notified) }))
		defer sub.Cancel()

		g.Expect(b.Post(1)).To(Succeed())
		g.Expect(b.Post(2)).To(Succeed())
		g.Expect(b.Post(3)).To(Succeed())
		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(first))
		sub.ClearError()
		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(second))
		g.Expect(got).To(Equal([]int{1, 2}))
		g.Expect(notified).NotTo(BeClosed())
		sub.Cancel()
		sub.ClearError()
		synctest.Wait()
		g.Expect(notified).To(BeClosed())
		g.Expect(b.Post(4)).To(Succeed())
		synctest.Wait()
		g.Expect(sub.Error()).To(BeIdenticalTo(second))
		g.Expect(got).To(Equal([]int{1, 2}))
	})
}

func TestCanceledCallbackCanStillReportItsError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		entered, release := make(chan struct{}), make(chan struct{})
		failure := errors.New("active callback failed")

		var (
			shutdown []error
			sub      Subscription
		)

		sub = b.Subscribe(func(int) error {
			close(entered)
			<-release

			return failure
		}, AfterCancelation(func() { shutdown = append(shutdown, sub.Error()) }))
		g.Expect(b.Post(1)).To(Succeed())
		<-entered
		sub.Cancel()
		sub.ClearError()
		close(release)
		synctest.Wait()
		sub.ClearError()
		g.Expect(sub.Error()).To(BeIdenticalTo(failure))
		g.Expect(shutdown).To(HaveExactElements(BeIdenticalTo(failure)))
	})
}

func TestConcurrentControlsCannotRestartCanceledSubscription(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()
		failure := errors.New("paused")

		var got []int

		sub := b.Subscribe(func(value int) error {
			got = append(got, value)

			return failure
		})
		g.Expect(b.Post(1)).To(Succeed())
		synctest.Wait()

		var controls sync.WaitGroup

		start := make(chan struct{})

		for range 100 {
			handle := sub

			controls.Go(func() {
				<-start

				_ = handle.Error()
				handle.ClearError()
				handle.Cancel()
			})
		}

		close(start)
		controls.Wait()
		g.Expect(b.Post(2)).To(Succeed())
		sub.ClearError()
		synctest.Wait()
		g.Expect(got).To(Equal([]int{1}))
	})
}
