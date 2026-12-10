package event

type Instance interface {
	// Dispatch fires the event selected by target and calls all the listeners
	// registered for it. A name target carries no value, so its listeners
	// receive the name string; a value target carries the event itself. args is
	// the payload, the event's Handle prepares it before the listeners see it.
	Dispatch(target Target, args []Arg) Result
	// DispatchName fires the event registered under name and calls all its
	// listeners, the short form of Dispatch(Name(name), nil) for the events
	// that carry no payload.
	DispatchName(name string) Result
	// Fake records the dispatched events instead of calling their listeners,
	// until Reset is called on the returned Fake. With no targets every event
	// is faked; otherwise only the ones selected by the targets are, as names
	// or wildcard patterns through Name, or as values through Of, and the
	// others still reach their listeners. Calling it again replaces the faked
	// events and keeps the records.
	Fake(targets ...Target) Fake
	// Listen registers the listeners of one registration on its target event.
	// Build the registration with On, OnFunc or Handle, and the target with
	// Name for a name or wildcard pattern such as "user.*", or with Of for an
	// event value.
	Listen(registration Registration) error

	// GetEvents gets all registered events.
	//
	// Deprecated: Use Listen instead, GetEvents will be removed in a future version.
	GetEvents() map[Event][]Listener
	// Job create a new event task.
	//
	// Deprecated: Use Dispatch instead, Job will be removed in a future version.
	Job(event Event, args []Arg) Task
	// Register event listeners to the application.
	//
	// Deprecated: Use Listen instead, Register will be removed in a future version.
	Register(map[Event][]Listener)
}

// Target selects an event, either by name or wildcard pattern through Name, or
// by value through Of.
type Target struct {
	name  string
	value Event
}

// Name selects an event by name, a wildcard pattern such as "user.*" matches
// every event sharing the prefix.
func Name(name string) Target {
	return Target{name: name}
}

// Of selects an event by value, the value names the event after its package
// qualified type.
func Of(event Event) Target {
	return Target{value: event}
}

// Name returns the name the target selects, empty for a value target.
func (t Target) Name() string {
	return t.name
}

// Event returns the value the target selects, nil for a name target.
func (t Target) Event() Event {
	return t.value
}

// ListenerFunc handles a dispatched event. It receives the event value or its
// name, whichever the dispatch carried, followed by the payload.
type ListenerFunc func(event any, args ...any) error

// Handler handles one event type through Handle. Invoke reports handled false
// when the dispatched event is not the type it was built for.
type Handler interface {
	Event() Event
	Invoke(event Event) (handled bool, err error)
	// Valid reports whether the handler has a function to invoke.
	Valid() bool
}

// Registration registers the listeners of one target event through
// Instance.Listen when the application builds.
type Registration struct {
	Target    Target
	Listeners []Listener
	Funcs     []ListenerFunc
	Handlers  []Handler
}

// On builds a Registration for target with Listener implementations.
func On(target Target, listeners ...Listener) Registration {
	return Registration{Target: target, Listeners: listeners}
}

// OnFunc builds a Registration for target with func(event any, args ...any)
// error closures.
func OnFunc(target Target, funcs ...ListenerFunc) Registration {
	return Registration{Target: target, Funcs: funcs}
}

// Handle builds a Registration for the event type of fn. The target is the zero
// value of that type, so its name comes from the type.
func Handle[T Event](fn func(T) error) Registration {
	var zero T

	return Registration{
		Target:   Of(zero),
		Handlers: []Handler{handler[T]{fn: fn}},
	}
}

type handler[T Event] struct {
	fn func(T) error
}

func (h handler[T]) Event() Event {
	var zero T

	return zero
}

func (h handler[T]) Invoke(event Event) (bool, error) {
	typed, ok := event.(T)
	if !ok {
		return false, nil
	}

	return true, h.fn(typed)
}

func (h handler[T]) Valid() bool {
	return h.fn != nil
}

type Event interface {
	// Handle the event.
	Handle(args []Arg) ([]Arg, error)
}

// Listener handles a dispatched event. It is registered through On, and
// through the deprecated Register.
type Listener interface {
	// Handle the event. A Listener receives only the canonical event name, never
	// the event object itself. Any event data it needs must travel in args so that
	// it behaves the same in process and through the queue.
	Handle(eventName string, args ...any) error
	// Queue configure the event queue options, the listener is pushed onto the
	// queue instead of running synchronously when Queue().Enable is true.
	Queue(args ...any) Queue
	// Signature returns the unique identifier for the listener.
	Signature() string
}

// Result aggregates the errors returned by the listeners of a single dispatch.
type Result interface {
	// Error returns all the listener errors joined into one, or nil when none failed.
	Error() error
	// Errors returns the error of each failed listener.
	Errors() []error
	// Failed reports whether any listener failed.
	Failed() bool
}

type Task interface {
	// Dispatch an event and call the listeners.
	Dispatch() error
}

type Arg struct {
	Value any
	Type  string
}

type Queue struct {
	Connection string
	Queue      string
	Enable     bool
}
