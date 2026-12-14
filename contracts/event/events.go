package event

type Instance interface {
	// Dispatch fires the event value and calls every listener registered under
	// its name. Args takes at most one payload slice, like queue.Job. The
	// event's own Handle prepares the payload before the listeners see it.
	Dispatch(event Event, args ...[]Arg) Result
	// DispatchName fires the event registered under name and calls every
	// listener. The listeners receive the name and args unchanged, no Handle
	// runs because a name carries no value.
	DispatchName(name string, args ...[]Arg) Result
	// Fake records the dispatched events instead of calling their listeners,
	// until Reset is called on the returned Fake. With no targets every event
	// is faked; otherwise only the given ones are, as event values or as names
	// or wildcard patterns such as "user.*", and the others still reach their
	// listeners. Calling it again replaces the faked events and keeps the
	// records.
	Fake(targets ...any) Fake
	// Listen registers the listeners of one entry. The event is Entry.Name when
	// set, otherwise the name of Entry.Event.
	Listen(entry Entry) error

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

// ListenerFunc handles a dispatched event. It receives the event value when its
// entry named one and the dispatch carried one, and the canonical event name
// otherwise, followed by the payload.
type ListenerFunc func(event any, args ...any) error

// Entry binds listeners to one event. Set Name for a name or wildcard pattern,
// or Event for a value that names itself. Build it with On, OnName, Func or
// FuncName.
type Entry struct {
	// Name is the event name or wildcard pattern, set by OnName and FuncName.
	Name string
	// Event is the event value, set by On and Func. Listen derives the name from
	// its type.
	Event     Event
	Listeners []Listener
	Funcs     []ListenerFunc
}

// On builds an Entry for the event value.
func On(event Event, listeners ...Listener) Entry {
	return Entry{Event: event, Listeners: listeners}
}

// OnName builds an Entry for a name or wildcard pattern.
func OnName(name string, listeners ...Listener) Entry {
	return Entry{Name: name, Listeners: listeners}
}

// Func builds an Entry for the event value with closures.
func Func(event Event, funcs ...ListenerFunc) Entry {
	return Entry{Event: event, Funcs: funcs}
}

// FuncName builds an Entry for a name or wildcard pattern with closures. The
// closures receive the canonical name of the event that matched.
func FuncName(name string, funcs ...ListenerFunc) Entry {
	return Entry{Name: name, Funcs: funcs}
}

type Event interface {
	// Handle the event.
	Handle(args []Arg) ([]Arg, error)
}

// Listener handles a dispatched event. It is registered through On and OnName,
// and through the deprecated Register.
type Listener interface {
	// Handle the event. The listener receives the event value when its entry
	// named one and the dispatch carried one, as On and Func register it. A name
	// registration receives the canonical event name instead: DispatchName
	// carries no value, and OnName and FuncName name no value either. Through the
	// queue the value arrives as a JSON copy, so an unexported field arrives
	// empty.
	Handle(event any, args ...any) error
	// Queue configure the event queue options, the listener is pushed onto the
	// queue instead of running synchronously when Queue().Enable is true.
	Queue(args ...any) Queue
	// Signature returns the unique identifier for the listener.
	Signature() string
}

// Result aggregates the errors returned by the listeners of a single dispatch.
type Result interface {
	Error() error
	Errors() []error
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
