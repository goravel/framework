package event

import (
	stderrors "errors"
	"reflect"
	"strings"

	"github.com/goravel/framework/contracts/event"
	contractsqueue "github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/errors"
)

// listener is the internal representation every accepted listener form is
// normalized to when it is registered, so that dispatching stays free of type
// switches.
type listener struct {
	// handle invokes the listener in the current goroutine, it is nil for
	// listeners that always go through the queue.
	handle func(eventName string, evt any, args []event.Arg) error
	// job is pushed onto the queue when the listener is queueable, nil otherwise.
	job contractsqueue.Job
	// queueOptions returns the queue options of the listener.
	queueOptions func(args ...any) event.Queue
	// signature is the unique identifier of the listener, empty for closures.
	signature string
	// identity distinguishes listeners sharing a signature, see listenerIdentity.
	identity any
	// legacy reports whether the listener came from the deprecated Register,
	// Register overwrites only the listeners it registered itself.
	legacy bool
	// wildcard reports whether the listener was registered on a wildcard pattern,
	// those listeners receive the event name instead of the event itself.
	wildcard bool
}

// wildcardEntry keeps wildcard registrations ordered, a map would make the
// invocation order of overlapping patterns such as "user.*" and "*.created"
// depend on Go's map iteration.
type wildcardEntry struct {
	pattern   string
	listeners []*listener
}

// queueJob adapts an event.Listener to the queue.Job interface, the queue
// only carries scalar arguments so the event name travels as the first one.
type queueJob struct {
	listener  event.Listener
	signature string
}

// newQueueJob resolves the listener's signature once, so that the worker and its
// panic recovery never have to call back into the listener.
func newQueueJob(l event.Listener) *queueJob {
	return &queueJob{listener: l, signature: l.Signature()}
}

func (j *queueJob) Signature() string {
	return j.signature
}

// Handle runs the listener from a queue worker. It recovers from a panic so that
// a faulty listener fails the job through the queue's own retry and failure
// handling instead of taking the worker process down.
func (j *queueJob) Handle(args ...any) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errors.EventListenerPanic.Args(j.signature, r)
		}
	}()

	if len(args) == 0 {
		return errors.EventQueueMissingEvent.Args(j.signature)
	}

	eventName, ok := args[0].(string)
	if !ok {
		return errors.EventQueueMissingEvent.Args(j.signature)
	}

	return j.listener.Handle(eventName, args[1:]...)
}

// Listen registers the listeners of one registration on its target event, see
// event.Instance for the accepted forms.
func (app *Application) Listen(registration event.Registration) error {
	name, err := targetName(registration.Target)
	if err != nil {
		return err
	}

	normalized, err := normalizeListeners(name, registration)
	if err != nil {
		return err
	}
	if len(normalized) == 0 {
		return errors.EventRegistrationNoListeners
	}

	var errs []error
	for _, l := range normalized {
		if err := app.addListener(name, l); err != nil {
			errs = append(errs, err)
		}
	}

	return stderrors.Join(errs...)
}

// normalizeListeners turns every listener form of a registration into its
// internal representation, rejecting all of them before anything is registered.
func normalizeListeners(name string, registration event.Registration) ([]*listener, error) {
	normalized := make([]*listener, 0, len(registration.Listeners)+len(registration.Funcs)+len(registration.Handlers))
	var errs []error

	for _, l := range registration.Listeners {
		n, err := newListener(l)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		normalized = append(normalized, n)
	}

	for _, fn := range registration.Funcs {
		n, err := newFuncListener(fn)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		normalized = append(normalized, n)
	}

	for _, h := range registration.Handlers {
		n, err := newHandlerListener(name, h)
		if err != nil {
			errs = append(errs, err)
			continue
		}

		normalized = append(normalized, n)
	}

	if len(errs) > 0 {
		return nil, stderrors.Join(errs...)
	}

	return normalized, nil
}

// targetName resolves the event name a target selects.
func targetName(target event.Target) (string, error) {
	if target.Name() == "" && target.Event() == nil {
		return "", errors.EventTargetEmpty
	}

	if name := target.Name(); name != "" {
		return name, nil
	}

	return getEventName(target.Event())
}

func (app *Application) addListener(name string, l *listener) error {
	job, err := app.claimQueueJob(l)
	if err != nil {
		return err
	}

	// Registering with the queue calls into code outside this module, it must not
	// run while the registry is locked.
	if job != nil {
		app.queue.Register([]contractsqueue.Job{job})
	}

	app.mu.Lock()
	defer app.mu.Unlock()

	if strings.Contains(name, "*") {
		l.wildcard = true
		// One entry per registration. Folding a repeated pattern into its earlier
		// entry would run its later listeners before the patterns registered in
		// between.
		app.wildcards = append(app.wildcards, wildcardEntry{pattern: name, listeners: []*listener{l}})

		return nil
	}

	app.listeners[name] = append(app.listeners[name], l)

	return nil
}

// claimQueueJob reserves the listener's signature, returning the job to register
// with the queue, or nil when the listener isn't queueable or its job is already
// registered. The queue resolves jobs by signature alone, so two different
// listeners sharing one signature would silently run each other's code.
func (app *Application) claimQueueJob(l *listener) (contractsqueue.Job, error) {
	app.mu.Lock()
	defer app.mu.Unlock()

	return app.claimQueueJobLocked(l)
}

// claimQueueJobLocked claims a queue signature while app.mu is already held.
func (app *Application) claimQueueJobLocked(l *listener) (contractsqueue.Job, error) {
	if l.job == nil {
		return nil, nil
	}

	if registered, ok := app.registered[l.signature]; ok {
		if registered != l.identity {
			return nil, errors.EventQueueDuplicateSignature.Args(l.signature)
		}

		return nil, nil
	}

	app.registered[l.signature] = l.identity

	return l.job, nil
}

// listenerIdentity returns a comparable identity for a listener, so that
// registering the same listener on several events is not mistaken for two
// listeners fighting over one signature. Listen only accepts pointers, the type
// fallback exists for the deprecated Register, which deduplicates by signature
// within each of its own calls.
func listenerIdentity(l any) any {
	if value := reflect.ValueOf(l); value.Kind() == reflect.Pointer {
		return value.Pointer()
	}

	return reflect.TypeOf(l)
}

// newListener normalizes an event.Listener into a listener.
func newListener(l event.Listener) (*listener, error) {
	if l == nil {
		return nil, errors.EventInvalidListener.Args("<nil>")
	}

	// The queue resolves a job by its signature, so listeners sharing one must
	// be distinguishable. Two values of the same type never are, which would
	// let one listener be queued and another executed.
	value := reflect.ValueOf(l)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return nil, errors.EventListenerNotPointer.Args(typeName(reflect.TypeOf(l)))
	}

	job := newQueueJob(l)
	if job.Signature() == "" {
		return nil, errors.EventListenerEmptySignature.Args(typeName(reflect.TypeOf(l)))
	}

	return &listener{
		handle: func(eventName string, evt any, args []event.Arg) error {
			return l.Handle(eventName, argValues(args)...)
		},
		job:          job,
		identity:     listenerIdentity(l),
		queueOptions: l.Queue,
		signature:    job.Signature(),
	}, nil
}

// newFuncListener normalizes a func(event any, args ...any) error closure.
func newFuncListener(fn event.ListenerFunc) (*listener, error) {
	if fn == nil {
		return nil, errors.EventInvalidListener.Args(typeName(reflect.TypeOf(fn)))
	}

	return &listener{
		handle: func(eventName string, evt any, args []event.Arg) error {
			return fn(evt, argValues(args)...)
		},
	}, nil
}

// newHandlerListener normalizes an event.Handler, which can only ever be called
// for the event type it was built for.
func newHandlerListener(name string, h event.Handler) (*listener, error) {
	if isNil(h) {
		return nil, errors.EventInvalidListener.Args(typeDisplay(reflect.TypeOf(h)))
	}
	if !h.Valid() {
		return nil, errors.EventInvalidListener.Args("<nil>")
	}

	handlerName, err := getEventName(h.Event())
	if err != nil {
		return nil, err
	}
	if handlerName != name {
		return nil, errors.EventListenerEventMismatch.Args(handlerName, name)
	}

	return &listener{
		handle: func(eventName string, evt any, args []event.Arg) error {
			value, ok := evt.(event.Event)
			if !ok {
				return errors.EventListenerTypeMismatch.Args(eventName, reflect.TypeOf(h.Event()).String(), evt)
			}

			handled, err := h.Invoke(value)
			if !handled {
				return errors.EventListenerTypeMismatch.Args(eventName, reflect.TypeOf(h.Event()).String(), evt)
			}

			return err
		},
	}, nil
}

// newLegacyListener wraps a listener registered through the deprecated Register.
// It behaves like any other listener, the flag only lets Register overwrite the
// listeners it registered itself without touching the ones added by Listen.
func newLegacyListener(l event.Listener, signature string) *listener {
	return &listener{
		handle: func(eventName string, evt any, args []event.Arg) error {
			return l.Handle(eventName, argValues(args)...)
		},
		job:          &queueJob{listener: l, signature: signature},
		identity:     listenerIdentity(l),
		legacy:       true,
		queueOptions: l.Queue,
		signature:    signature,
	}
}

// getEventName returns the name of an event value, its package qualified type.
func getEventName(evt event.Event) (string, error) {
	t := reflect.TypeOf(evt)
	if !isEventType(t) {
		return "", errors.EventInvalidEvent.Args(evt)
	}

	return typeName(t), nil
}

// isEventType reports whether a type is a named struct or a pointer to one.
func isEventType(t reflect.Type) bool {
	if t == nil {
		return false
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t.Kind() == reflect.Struct && t.Name() != "" && t.PkgPath() != ""
}

// typeName returns the fully qualified name of a type, pointers are followed so
// that *events.UserCreated and events.UserCreated share a name. Event names use
// the full import path so two packages named events do not collide.
func typeName(t reflect.Type) string {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t == nil || t.Name() == "" {
		return ""
	}

	return t.PkgPath() + "." + t.Name()
}

// typeDisplay returns the fully qualified name of a type, "<nil>" when there is
// none.
func typeDisplay(t reflect.Type) string {
	if t == nil {
		return "<nil>"
	}

	return typeName(t)
}

// matchWildcard reports whether a name matches a pattern in which "*" stands for
// any sequence of characters. It allocates nothing, unlike compiling the pattern
// into a regular expression on every match.
func matchWildcard(pattern, name string) bool {
	if pattern == name {
		return true
	}

	// The segments between the asterisks have to appear in order, the first one
	// anchored at the start and the last one at the end.
	first := true
	for {
		star := strings.IndexByte(pattern, '*')
		if star < 0 {
			break
		}

		segment := pattern[:star]
		if first {
			if !strings.HasPrefix(name, segment) {
				return false
			}
		} else {
			index := strings.Index(name, segment)
			if index < 0 {
				return false
			}

			name = name[index:]
		}

		name = name[len(segment):]
		pattern = pattern[star+1:]
		first = false
	}

	if first {
		return pattern == name
	}

	return strings.HasSuffix(name, pattern)
}
