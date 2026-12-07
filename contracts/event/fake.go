package event

// Fake records the events dispatched while faking instead of calling their
// listeners.
//
// The target parameter of the methods below selects the event to look for, with
// Name for its name or a wildcard pattern such as "user.*", or with Of for an
// event value.
type Fake interface {
	// AssertDispatched reports whether the event was dispatched, and when
	// assertions are given, whether one of its dispatches matches all of them.
	AssertDispatched(target Target, assertion ...func(dispatched Dispatched) bool) bool
	// AssertDispatchedTimes reports whether the event was dispatched the
	// given number of times.
	AssertDispatchedTimes(target Target, times int) bool
	// AssertListening reports whether the listener is registered for the
	// event, directly or through a matching wildcard pattern. Closures built
	// with OnFunc and typed handlers built with Handle have no signature, so
	// they can not be asserted.
	AssertListening(target Target, listener Listener) bool
	// AssertListeningSignature reports whether a listener with the signature is
	// registered for the event, directly or through a matching wildcard pattern.
	AssertListeningSignature(target Target, signature string) bool
	// AssertNotDispatched reports whether the event was not dispatched, and
	// when assertions are given, whether none of its dispatches matches all
	// of them.
	AssertNotDispatched(target Target, assertion ...func(dispatched Dispatched) bool) bool
	// AssertNothingDispatched reports whether no faked event was dispatched.
	AssertNothingDispatched() bool
	// Dispatched returns the dispatches of the event, only those matching
	// every given filter.
	Dispatched(target Target, filter ...func(dispatched Dispatched) bool) []Dispatched
	// Reset stops faking: the listeners are called again and the records are
	// cleared.
	Reset()
}

// Dispatched is an event recorded by the fake.
type Dispatched interface {
	// Arg returns the value of the argument at index, or nil when there is
	// none.
	Arg(index int) any
	// Args returns a copy of the payload passed to Dispatch. The listeners
	// are not called, so Event.Handle does not prepare it either.
	Args() []Arg
	// Target returns the selector the event was dispatched with.
	Target() Target
	// HasArg reports whether one of the arguments has the value, compared
	// with reflect.DeepEqual.
	HasArg(value any) bool
	// Name returns the name the event was dispatched under, the one a
	// wildcard listener would receive.
	Name() string
}
