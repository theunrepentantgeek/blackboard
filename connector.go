package blackboard

import (
	"reflect"
	"sync"

	"github.com/rotisserie/eris"
)

// Connector owns one named source per connected fact type on a board.
// Construct it with Blackboard.OpenConnector or Blackboard.MustOpenConnector.
// A Connector must not be copied. Its methods are safe for concurrent use
// through the same pointer. A nil or zero-value Connector panics synchronously.
type Connector struct {
	board *Blackboard
	name  string

	mu      sync.Mutex
	closed  bool
	sources map[reflect.Type]connectorSource
	order   []connectorSource
}

type connectorSource interface {
	Complete()
	Cancel()
}

// OpenConnector claims name for the lifetime of the board without registering
// any sources. It returns an error matching ErrSourceNameEmpty for an empty name
// or ErrSourceNameInUse for a previously claimed name. Existing standalone
// sources do not prevent a claim; a clash is reported when connecting their type.
// An invalid board panics synchronously.
func (b *Blackboard) OpenConnector(name string) (*Connector, error) {
	b.validate()

	if name == "" {
		return nil, eris.Wrapf(ErrSourceNameEmpty, "open connector %q", name)
	}

	b.claimsMu.Lock()
	defer b.claimsMu.Unlock()

	if _, exists := b.claims[name]; exists {
		return nil, eris.Wrapf(ErrSourceNameInUse, "open connector %q", name)
	}

	if b.claims == nil {
		b.claims = make(map[string]struct{})
	}

	b.claims[name] = struct{}{}

	return &Connector{board: b, name: name}, nil
}

// MustOpenConnector is like OpenConnector but panics instead of returning an error.
func (b *Blackboard) MustOpenConnector(name string) *Connector {
	connector, err := b.OpenConnector(name)
	if err != nil {
		panic(err)
	}

	return connector
}

// Post appends a fact to the history of its exact type T, creating the
// connector's named source for T on first use. It panics with an error matching
// ErrSourceClosed after termination or ErrSourceNameInUse on a source name
// clash. A clash cancels the connector before Post panics.
func (c *Connector) Post[T any](fact T) {
	source, err := c.source[T]()
	if err != nil {
		panic(err)
	}

	source.Post(fact)
}

// Connect registers the connector's source for the exact type T without
// appending a fact. If the type is already connected, it does nothing. Even
// an empty connected source records a named boundary when the connector ends.
// Connect returns an error matching ErrSourceClosed after termination or
// ErrSourceNameInUse on a source name clash. A clash cancels the connector.
func (c *Connector) Connect[T any]() error {
	_, err := c.source[T]()

	return err
}

// MustConnect is like Connect but panics instead of returning an error.
// Use it up front for every type the connector promises to produce.
func (c *Connector) MustConnect[T any]() {
	if err := c.Connect[T](); err != nil {
		panic(err)
	}
}

// Complete ends every connected source successfully, recording one named
// boundary per connected type. Unused types get no boundary. Only the first
// call to Complete or Cancel takes effect.
func (c *Connector) Complete() {
	c.finish(connectorSource.Complete)
}

// Cancel ends every connected source without declaring success. It records
// cancellation boundaries without removing facts. Only the first call to
// Complete or Cancel takes effect.
func (c *Connector) Cancel() {
	c.finish(connectorSource.Cancel)
}

func (c *Connector) source[T any]() (Source[T], error) {
	c.validate()

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return Source[T]{}, eris.Wrapf(ErrSourceClosed, "connector %q", c.name)
	}

	key := reflect.TypeFor[T]()
	if source, exists := c.sources[key]; exists {
		return source.(Source[T]), nil //nolint:revive // The map key is the source's exact fact type.
	}

	source, err := c.board.history[T]().openSource(c.name)
	if err != nil {
		c.finishLocked(connectorSource.Cancel)

		return Source[T]{}, eris.Wrapf(err, "connect source %q for %v", c.name, key)
	}

	if c.sources == nil {
		c.sources = make(map[reflect.Type]connectorSource)
	}

	c.sources[key] = source
	c.order = append(c.order, source)

	return source, nil
}

func (c *Connector) finish(end func(connectorSource)) {
	c.validate()

	c.mu.Lock()
	defer c.mu.Unlock()

	c.finishLocked(end)
}

func (c *Connector) finishLocked(end func(connectorSource)) {
	if c.closed {
		return
	}

	c.closed = true

	for _, source := range c.order {
		end(source)
	}
}

func (c *Connector) validate() {
	if c == nil || c.board == nil {
		panic("blackboard: invalid Connector; use OpenConnector")
	}
}
