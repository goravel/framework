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

// Dispatch fires the event value and calls every listener registered under its
// name, both the ones registered on the event itself and the ones registered on
// a matching wildcard pattern. Every listener runs, the returned result carries
// the errors of the ones that failed.
func (app *Application) Dispatch(evt event.Event, args ...[]event.Arg) event.Result {
	name, err := getEventName(evt)
	if err != nil {
		return newResult([]error{err})
	}

	return newResult(dispatch(app.queue, app.fake, evt, name, app.prepareListeners(name), firstArgs(args), dispatchModeDispatch))
}

// DispatchName fires the event registered under name, for the events that carry
// no value. Its listeners receive the name and args unchanged.
func (app *Application) DispatchName(name string, args ...[]event.Arg) event.Result {
	if name == "" {
		return newResult([]error{errors.EventNameEmpty})
	}

	return newResult(dispatch(app.queue, app.fake, nil, name, app.prepareListeners(name), firstArgs(args), dispatchModeDispatch))
}

// firstArgs takes the payload of a variadic Dispatch, at most one slice is used,
// the trade-off queue.Job makes.
func firstArgs(args [][]event.Arg) []event.Arg {
	if len(args) == 0 {
		return nil
	}

	return args[0]
}

// dispatch is the single pipeline behind both Dispatch and the deprecated Task.
// The listeners are snapshotted by the caller, so a listener registering another
// listener only affects later dispatches. A faked event is recorded instead,
// whichever entry point dispatched it.
func dispatch(queue contractsqueue.Queue, fake *Fake, evt event.Event, eventName string, listeners []*listener, args []event.Arg, mode dispatchMode) []error {
	if fake.record(evt, eventName, args) {
		return nil
	}

	if len(listeners) == 0 {
		if mode.requireListeners {
			return []error{errors.EventListenerNotBind.Args(dispatchedValue(eventName, evt))}
		}

		// Without a listener there is nothing to prepare the payload for, so the
		// event's own Handle is not run either.
		return nil
	}

	// An event.Event prepares its own payload before the listeners see it, the
	// behaviour the deprecated Task has always had.
	if evt != nil {
		handled, err := handleEvent(evt, eventName, args)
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
func callListener(queue contractsqueue.Queue, l *listener, eventName string, evt event.Event, args []event.Arg) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.EventListenerPanic.Args(eventName, r)
		}
	}()

	// A wildcard registration matches event names rather than event values, so
	// its listeners only ever see the name of the event that matched.
	if l.wildcard {
		evt = nil
	}

	var options event.Queue
	if l.queueOptions != nil {
		options = l.queueOptions(argValues(args)...)
	}

	if l.job != nil && options.Enable {
		// A listener registered on the name still receives the value the dispatch
		// carries, so the worker needs its type to rebuild it.
		l.job.types.addEvent(evt)

		queued, err := queueArgs(eventName, evt, args)
		if err != nil {
			return err
		}

		return dispatchToQueue(queue, l.job, options, queued)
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
