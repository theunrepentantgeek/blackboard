package blackboard

import (
	"sync"
	"testing"
	"testing/synctest"

	. "github.com/onsi/gomega"
)

func TestOpenConnectorClaimsWithoutRegisteringSources(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	connector, err := b.OpenConnector("scanner")
	g.Expect(err).To(Succeed())

	b.Post(1)
	connector.Complete()
	g.Expect(b.history[int]().items).To(Equal([]item[int]{{kind: itemKindFact, fact: 1}}))
}

func TestOpenConnectorRejectsEmptyAndClaimedNames(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	connector, err := b.OpenConnector("")
	g.Expect(err).To(MatchError(ErrSourceNameEmpty))
	g.Expect(err).NotTo(BeIdenticalTo(ErrSourceNameEmpty))
	g.Expect(connector).To(BeNil())

	b.MustOpenConnector("scanner").Cancel()
	connector, err = b.OpenConnector("scanner")
	g.Expect(err).To(MatchError(ErrSourceNameInUse))
	g.Expect(err.Error()).To(ContainSubstring("scanner"))
	g.Expect(connector).To(BeNil())

	other, err := NewBlackBoard().OpenConnector("scanner")
	g.Expect(err).To(Succeed())
	other.Complete()
}

func TestOpenConnectorAllowsExistingStandaloneSource(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	source, err := b.Open[int]("scanner")
	g.Expect(err).To(Succeed())

	defer source.Cancel()

	connector, err := b.OpenConnector("scanner")
	g.Expect(err).To(Succeed())
	connector.Cancel()
	source.Post(1)
	g.Expect(b.All[int]()).To(Equal([]int{1}))
}

func TestOpenConnectorConcurrentClaim(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	const count = 32

	start := make(chan struct{})
	results := make(chan error, count)

	var work sync.WaitGroup
	for range count {
		work.Go(func() {
			<-start

			connector, err := b.OpenConnector("scanner")
			if err == nil {
				connector.Cancel()
			}

			results <- err
		})
	}

	close(start)
	work.Wait()
	close(results)

	successes := 0

	for err := range results {
		if err == nil {
			successes++
		} else {
			g.Expect(err).To(MatchError(ErrSourceNameInUse))
		}
	}

	g.Expect(successes).To(Equal(1))
}

func TestOpenConnectorRejectsInvalidBoards(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	for _, b := range []*Blackboard{nil, {}} {
		g.Expect(func() { _, _ = b.OpenConnector("scanner") }).To(Panic())
	}
}

func TestMustOpenConnectorPanicsOnClaimedName(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	defer b.MustOpenConnector("scanner").Cancel()

	g.Expect(func() { b.MustOpenConnector("scanner") }).To(PanicWith(MatchError(ErrSourceNameInUse)))
}

func TestConnectorPostReusesSourcesByExactType(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	type module int

	b := NewBlackBoard()

	connector := b.MustOpenConnector("scanner")
	defer connector.Cancel()

	connector.Post(1)
	connector.Post(module(2))
	connector.Post(3)
	connector.Post(1)

	g.Expect(b.All[int]()).To(Equal([]int{1, 3, 1}))
	g.Expect(b.All[module]()).To(Equal([]module{2}))
}

func TestConnectorPostRacesFirstUse(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()

	connector := b.MustOpenConnector("scanner")
	defer connector.Cancel()

	const count = 32

	start := make(chan struct{})
	want := make([]int, count)

	var work sync.WaitGroup

	for i := range count {
		want[i] = i

		work.Go(func() {
			<-start
			connector.Post(i)
		})
	}

	close(start)
	work.Wait()

	g.Expect(b.All[int]()).To(ConsistOf(want))
}

func TestConnectorConnectRecordsAnEmptyLifetime(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)
	b := NewBlackBoard()
	connector := b.MustOpenConnector("scanner")

	connector.MustConnect[int]()
	g.Expect(connector.Connect[int]()).To(Succeed())
	g.Expect(b.history[int]().items).To(BeEmpty())
	g.Expect(func() { b.Post(1) }).To(PanicWith(MatchError(ErrSourcesOpen)))

	connector.Complete()
	g.Expect(b.history[int]().items).To(Equal([]item[int]{{kind: itemKindCompletion, sourceName: "scanner"}}))
}

func TestConnectorCompleteDeliversMilestoneAfterFacts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		g := NewWithT(t)
		b := NewBlackBoard()

		var events []string

		sub := b.Subscribe(func(fact string) error {
			events = append(events, fact)

			return nil
		}, WhenAllSourcesComplete(func() { events = append(events, "milestone") }, "scanner"))
		defer sub.Cancel()

		func() {
			connector := b.MustOpenConnector("scanner")
			defer connector.Cancel()

			connector.Post("fact")
			connector.Post(1)
			synctest.Wait()
			g.Expect(events).To(Equal([]string{"fact"}))
			connector.Complete()
		}()

		synctest.Wait()
		g.Expect(events).To(Equal([]string{"fact", "milestone"}))
		g.Expect(b.history[string]().items).To(Equal([]item[string]{
			{kind: itemKindFact, fact: "fact"},
			{kind: itemKindCompletion, sourceName: "scanner"},
		}))
		g.Expect(b.history[int]().items).To(Equal([]item[int]{
			{kind: itemKindFact, fact: 1},
			{kind: itemKindCompletion, sourceName: "scanner"},
		}))
		g.Expect(b.history[bool]().items).To(BeEmpty())
	})
}

func TestConnectorTerminalCallsRace(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	for range 32 {
		b := NewBlackBoard()
		connector := b.MustOpenConnector("scanner")
		connector.MustConnect[int]()
		connector.MustConnect[string]()

		start := make(chan struct{})

		var work sync.WaitGroup
		work.Go(func() {
			<-start
			connector.Complete()
		})
		work.Go(func() {
			<-start
			connector.Cancel()
		})
		close(start)
		work.Wait()

		intEvents := b.history[int]().items
		g.Expect(intEvents).To(Or(
			Equal([]item[int]{{kind: itemKindCompletion, sourceName: "scanner"}}),
			Equal([]item[int]{{kind: itemKindCancellation, sourceName: "scanner"}}),
		))
		g.Expect(b.history[string]().items).To(Equal([]item[string]{
			{kind: intEvents[0].kind, sourceName: "scanner"},
		}))
	}
}

func TestConnectorClashCancelsOwnedSources(t *testing.T) {
	t.Parallel()

	for name, clash := range map[string]func(*Connector) any{
		"post": func(c *Connector) any { return capturePanic(func() { c.Post("rejected") }) },
		"connect": func(c *Connector) any {
			return c.Connect[string]()
		},
		"must connect": func(c *Connector) any { return capturePanic(c.MustConnect[string]) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)
			b := NewBlackBoard()

			standalone, err := b.Open[string]("scanner")
			g.Expect(err).To(Succeed())

			defer standalone.Cancel()

			connector := b.MustOpenConnector("scanner")
			connector.Post(1)
			connector.MustConnect[bool]()

			clashErr, ok := clash(connector).(error)
			g.Expect(ok).To(BeTrue())
			g.Expect(clashErr).To(MatchError(ErrSourceNameInUse))
			g.Expect(clashErr.Error()).To(And(ContainSubstring("scanner"), ContainSubstring("string")))
			g.Expect(b.history[int]().items).To(Equal([]item[int]{
				{kind: itemKindFact, fact: 1},
				{kind: itemKindCancellation, sourceName: "scanner"},
			}))
			g.Expect(b.history[bool]().items).To(Equal([]item[bool]{
				{kind: itemKindCancellation, sourceName: "scanner"},
			}))
			standalone.Post("accepted")
			g.Expect(b.history[string]().items).To(Equal([]item[string]{{kind: itemKindFact, fact: "accepted"}}))
			g.Expect(func() { connector.Post(2) }).To(PanicWith(MatchError(ErrSourceClosed)))
		})
	}
}

func TestConnectorRejectsUseAfterClose(t *testing.T) {
	t.Parallel()

	for name, closeConnector := range map[string]func(*Connector){
		"completed": (*Connector).Complete,
		"canceled":  (*Connector).Cancel,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g := NewWithT(t)
			b := NewBlackBoard()
			connector := b.MustOpenConnector("scanner")
			connector.MustConnect[int]()
			closeConnector(connector)

			g.Expect(connector.Connect[int]()).To(MatchError(ErrSourceClosed))
			g.Expect(connector.Connect[string]()).To(MatchError(ErrSourceClosed))
			g.Expect(connector.MustConnect[string]).To(PanicWith(MatchError(ErrSourceClosed)))
			g.Expect(func() { connector.Post(1) }).To(PanicWith(MatchError(ErrSourceClosed)))
			g.Expect(func() { connector.Post("rejected") }).To(PanicWith(MatchError(ErrSourceClosed)))
			g.Expect(b.All[int]()).To(BeEmpty())
			b.Post("direct")
			g.Expect(b.history[string]().items).To(Equal([]item[string]{{kind: itemKindFact, fact: "direct"}}))
		})
	}
}

func TestConnectorPostRacesCompletion(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	for range 32 {
		b := NewBlackBoard()
		connector := b.MustOpenConnector("scanner")
		connector.MustConnect[int]()

		start := make(chan struct{})

		var (
			postPanic any
			work      sync.WaitGroup
		)

		work.Go(func() {
			<-start

			postPanic = capturePanic(func() { connector.Post(1) })
		})
		work.Go(func() {
			<-start
			connector.Complete()
		})
		close(start)
		work.Wait()

		boundary := item[int]{kind: itemKindCompletion, sourceName: "scanner"}
		if postPanic == nil {
			g.Expect(b.history[int]().items).To(Equal([]item[int]{{kind: itemKindFact, fact: 1}, boundary}))
		} else {
			err, ok := postPanic.(error)
			g.Expect(ok).To(BeTrue())
			g.Expect(err).To(MatchError(ErrSourceClosed))
			g.Expect(b.history[int]().items).To(Equal([]item[int]{boundary}))
		}
	}
}

func TestConnectorRejectsInvalidHandles(t *testing.T) {
	t.Parallel()
	g := NewWithT(t)

	for _, connector := range []*Connector{nil, {}} {
		g.Expect(func() { connector.Post(1) }).To(Panic())
		g.Expect(func() { _ = connector.Connect[int]() }).To(Panic())
		g.Expect(connector.MustConnect[int]).To(Panic())
		g.Expect(connector.Complete).To(Panic())
		g.Expect(connector.Cancel).To(Panic())
	}
}
