package event

import (
	"slices"

	"github.com/goravel/framework/contracts/event"
	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/errors"
)

// dispatchMode carries the differences between the two entry points into the
// shared pipeline. Dispatch runs every listener and reports all the failures,
// while the deprecated Task keeps its fail fast behaviour, so that a listener
// error still prevents the jobs behind it from being queued.
type dispatchMode struct {
	requireListeners bool
	stopOnError      bool
}

var (
	dispatchModeDispatch = dispatchMode{}
	dispatchModeTask     = dispatchMode{requireListeners: true, stopOnError: true}
)

// Dispatch fires the event selected by target and calls all the listeners
// registered for it, both the ones registered on the event itself and the ones
// registered on a matching wildcard pattern. Every listener runs, the returned
// result carries the errors of the ones that failed.
func (app *Application) Dispatch(target event.Target, args []event.Arg) event.Result {
	name, err := targetName(target)
	if err != nil {
		return newResult([]error{err})
	}

	return newResult(dispatch(app.queue, app.fake, target, name, app.prepareListeners(name), args, dispatchModeDispatch))
}

// DispatchName fires the event registered under name, the short form of
// Dispatch(Name(name), nil) for the events that carry no payload.
func (app *Application) DispatchName(name string) event.Result {
	return app.Dispatch(event.Name(name), nil)
}

// dispatch is the single pipeline behind both Dispatch and the deprecated Task.
// The listeners are snapshotted by the caller, so a listener registering another
// listener only affects later dispatches. A faked event is recorded instead,
// whichever entry point dispatched it.
func dispatch(queue contractsqueue.Queue, fake *Fake, target event.Target, eventName string, listeners []*listener, args []event.Arg, mode dispatchMode) []error {
	if fake.record(target, eventName, args) {
		return nil
	}

	// A name target never carries a value, so its listeners receive the name.
	evt := any(eventName)
	if value := target.Event(); value != nil {
		evt = value
	}

	if len(listeners) == 0 {
		if mode.requireListeners {
			return []error{errors.EventListenerNotBind.Args(evt)}
		}

		// Without a listener there is nothing to prepare the payload for, so the
		// event's own Handle is not run either.
		return nil
	}

	// An event.Event prepares its own payload before the listeners see it, the
	// behaviour the deprecated Task has always had.
	if e := target.Event(); e != nil {
		handled, err := handleEvent(e, eventName, args)
		if err != nil {
			return []error{err}
		}

		args = handled
	}

	var errs []error
	for _, l := range listeners {
		if err := callListener(queue, l, eventName, evt, args); err != nil {
			errs = append(errs, err)
			if mode.stopOnError {
				break
			}
		}
	}

	return errs
}

// handleEvent lets the event prepare its payload, containing a panic the same
// way a panicking listener is contained, so that a faulty event fails its own
// dispatch instead of unwinding the caller.
func handleEvent(e event.Event, eventName string, args []event.Arg) (handled []event.Arg, err error) {
	defer func() {
		if r := recover(); r != nil {
			handled, err = nil, errors.EventHandlePanic.Args(eventName, r)
		}
	}()

	return e.Handle(args)
}

// callListener runs a single listener, a panicking listener fails on its own
// without breaking the rest of the dispatch.
func callListener(queue contractsqueue.Queue, l *listener, eventName string, evt any, args []event.Arg) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.EventListenerPanic.Args(eventName, r)
		}
	}()

	var options event.Queue
	if l.queueOptions != nil {
		options = l.queueOptions(argValues(args)...)
	}

	if l.job != nil && options.Enable {
		return dispatchToQueue(queue, l.job, options, queueArgs(eventName, args))
	}

	// Wildcard listeners are registered on a pattern rather than on an event, so
	// they receive the name of the event that matched.
	if l.wildcard {
		return l.handle(eventName, eventName, args)
	}

	return l.handle(eventName, evt, args)
}

// prepareListeners snapshots the listeners of an event, the exact matches first
// and then the wildcard ones in registration order.
func (app *Application) prepareListeners(eventName string) []*listener {
	app.mu.RLock()
	defer app.mu.RUnlock()

	listeners := slices.Clone(app.listeners[eventName])
	for _, wildcard := range app.wildcards {
		if matchWildcard(wildcard.pattern, eventName) {
			listeners = append(listeners, wildcard.listeners...)
		}
	}

	return listeners
}
