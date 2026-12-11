package event

// Fake records the events dispatched while faking instead of calling their
// listeners.
//
// Every assertion takes a target: an event value, matched by its name, or a
// string. A string in a dispatched assertion is a name or a wildcard pattern
// such as "user.*". A string in a listening assertion is the event name to look
// up, and a listener registered on a matching wildcard pattern is still found.
type Fake interface {
	// AssertDispatched reports whether target was dispatched, and when
	// assertions are given, whether one of its dispatches matches all of them.
	AssertDispatched(target any, assertion ...func(dispatched Dispatched) bool) bool
	// AssertDispatchedTimes reports whether target was dispatched the given
	// number of times.
	AssertDispatchedTimes(target any, times int) bool
	// AssertListening reports whether the listener is registered for target,
	// directly or through a matching wildcard pattern. Closures built with
	// OnFunc and typed handlers built with Handle have no signature, so they can
	// not be asserted.
	AssertListening(target any, listener Listener) bool
	// AssertListeningSignature reports whether a listener with the signature is
	// registered for target, directly or through a matching wildcard pattern.
	AssertListeningSignature(target any, signature string) bool
	// AssertNotDispatched reports whether target was not dispatched, and when
	// assertions are given, whether none of its dispatches matches all of them.
	AssertNotDispatched(target any, assertion ...func(dispatched Dispatched) bool) bool
	// AssertNothingDispatched reports whether no faked event was dispatched.
	AssertNothingDispatched() bool
	// Dispatched returns the dispatches of target, only those matching every
	// given filter.
	Dispatched(target any, filter ...func(dispatched Dispatched) bool) []Dispatched
	// DispatchedName returns the dispatches recorded under the exact name, the
	// reader for a DispatchName call.
	DispatchedName(name string, filter ...func(dispatched Dispatched) bool) []Dispatched
	// Reset stops faking: the listeners are called again and the records are
	// cleared.
	Reset()
}

// Dispatched is an event recorded by the fake.
type Dispatched interface {
	// Arg returns the value of the argument at index, or nil when there is none.
	Arg(index int) any
	// Args returns a copy of the payload passed to Dispatch. The listeners are
	// not called, so Event.Handle does not prepare it either.
	Args() []Arg
	// Event returns the dispatched value, nil for a DispatchName call.
	Event() Event
	// HasArg reports whether one of the arguments has the value, compared with
	// reflect.DeepEqual.
	HasArg(value any) bool
	// Name returns the name the event was dispatched under.
	Name() string
}
