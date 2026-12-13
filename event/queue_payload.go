package event

import (
	"encoding/json"
	"reflect"
	"sync"

	"github.com/goravel/framework/contracts/event"
	"github.com/goravel/framework/errors"
)

// eventTypeRegistry resolves the type a queued event is rebuilt from. One
// listener may be bound to several events and shares one queue job, so the job
// looks the type up by the name the payload carries.
type eventTypeRegistry struct {
	mu    sync.RWMutex
	types map[string]reflect.Type
}

func newEventTypeRegistry() *eventTypeRegistry {
	return &eventTypeRegistry{types: map[string]reflect.Type{}}
}

// addEvent remembers the exact type of evt, pointer included, so that the worker
// rebuilds the shape the registration named. A value that names no event is
// ignored.
func (r *eventTypeRegistry) addEvent(evt event.Event) {
	if r == nil {
		return
	}

	name, err := getEventName(evt)
	if err != nil {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.types[name] = reflect.TypeOf(evt)
}

func (r *eventTypeRegistry) get(name string) (reflect.Type, bool) {
	if r == nil {
		return nil, false
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	t, ok := r.types[name]

	return t, ok
}

// dispatchedValue is what a listener receives: the event when the dispatch
// carried one, the name otherwise.
func dispatchedValue(eventName string, evt event.Event) any {
	if evt != nil {
		return evt
	}

	return eventName
}

// encodeEvent serializes an event for the queue, and reports the empty string
// when the dispatch carried no value to send.
func encodeEvent(eventName string, evt event.Event) (string, error) {
	if evt == nil {
		return "", nil
	}

	encoded, err := json.Marshal(evt)
	if err != nil {
		return "", errors.EventQueueEventNotJSON.Args(eventName, err)
	}

	return string(encoded), nil
}

// decodeEvent rebuilds the event the dispatcher queued, as the pointer or value
// the registration named.
func decodeEvent(eventType reflect.Type, payload string) (any, error) {
	pointer := eventType.Kind() == reflect.Pointer
	if pointer {
		eventType = eventType.Elem()
	}

	fresh := reflect.New(eventType)
	if err := json.Unmarshal([]byte(payload), fresh.Interface()); err != nil {
		return nil, err
	}
	if pointer {
		return fresh.Interface(), nil
	}

	return fresh.Elem().Interface(), nil
}
