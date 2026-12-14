package event

import (
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/goravel/framework/contracts/event"
	"github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/errors"
	mocksqueue "github.com/goravel/framework/mocks/queue"
)

func TestApplication_Dispatch(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var received []any
	assert.NoError(t, app.Listen(event.Func(&userCreated{}, func(evt any, args ...any) error {
		received = append(received, evt, args)

		return nil
	})))

	evt := &userCreated{}
	result := app.Dispatch(evt, []event.Arg{{Type: "string", Value: "goravel"}})

	assert.False(t, result.Failed())
	assert.NoError(t, result.Error())
	assert.Equal(t, []any{evt, []any{"goravel"}}, received)
}

func TestApplication_DispatchWithoutPayload(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Once()

	listener := &recordingListener{signature: "app.started"}
	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.OnName("app.started", listener)))

	assert.False(t, app.DispatchName("app.started").Failed())
	assert.Equal(t, []any{"app.started"}, listener.events)
}

func TestApplication_DispatchName(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Once()

	listener := &recordingListener{signature: "app"}
	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.OnName("app.*", listener)))

	// A wildcard listener receives the name of the event that matched.
	assert.False(t, app.DispatchName("app.started").Failed())
	assert.Equal(t, []any{"app.started"}, listener.events)
}

func TestApplication_DispatchNameEmpty(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	result := app.DispatchName("")

	assert.True(t, result.Failed())
	assert.EqualError(t, result.Error(), errors.EventNameEmpty.Error())
}

func TestApplication_DispatchNameWithAndWithoutArgs(t *testing.T) {
	app := newFakeTestApp(t)
	fake := app.Fake()

	app.DispatchName("order.shipped")
	app.DispatchName("order.shipped", nil)

	assert.True(t, fake.AssertDispatchedTimes("order.shipped", 2))

	records := fake.Dispatched("order.shipped")
	assert.Empty(t, records[0].Args())
	assert.Empty(t, records[1].Args())
}

func TestApplication_DispatchWildcard(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Twice()

	patternListener := &recordingListener{signature: "pattern"}
	typeListener := &recordingListener{signature: "type"}

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.OnName("user.*", patternListener)))
	assert.NoError(t, app.Listen(event.OnName("github.com/goravel/framework/event.*", typeListener)))

	assert.False(t, app.DispatchName("user.created").Failed())
	assert.False(t, app.DispatchName("user.updated").Failed())
	assert.False(t, app.DispatchName("user.created").Failed())
	assert.False(t, app.DispatchName("order.placed").Failed())
	assert.False(t, app.Dispatch(&userCreated{}, nil).Failed())

	// Wildcard listeners receive the name of the event that matched.
	assert.Equal(t, []any{"user.created", "user.updated", "user.created"}, patternListener.events)
	assert.Equal(t, []any{"github.com/goravel/framework/event.userCreated"}, typeListener.events)
}

func TestApplication_DispatchFuncNameWildcard(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var received []any
	assert.NoError(t, app.Listen(event.FuncName("user.*", func(evt any, args ...any) error {
		received = append(received, evt)

		return nil
	})))

	assert.False(t, app.DispatchName("user.created").Failed())
	assert.Equal(t, []any{"user.created"}, received)
}

func TestApplication_DispatchMatchesAPatternRegisteredLater(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Twice()

	first := &recordingListener{signature: "first"}
	second := &recordingListener{signature: "second"}

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.OnName("user.*", first)))
	assert.False(t, app.DispatchName("user.created").Failed())

	assert.NoError(t, app.Listen(event.OnName("user.cre*", second)))
	assert.False(t, app.DispatchName("user.created").Failed())

	assert.Len(t, first.events, 2)
	assert.Len(t, second.events, 1)
}

func TestApplication_DispatchWithoutListeners(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	result := app.DispatchName("user.created")

	assert.False(t, result.Failed())
	assert.Nil(t, result.Errors())
	assert.NoError(t, result.Error())
}

func TestApplication_DispatchCollectsEveryListenerError(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Times(3)

	first := &recordingListener{signature: "first", err: errors.New("first")}
	second := &recordingListener{signature: "second"}
	third := &recordingListener{signature: "third", err: errors.New("second")}

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.OnName("user.created", first, second, third)))

	result := app.DispatchName("user.created")

	assert.Len(t, first.events, 1)
	assert.Len(t, second.events, 1)
	assert.Len(t, third.events, 1)
	assert.True(t, result.Failed())
	assert.Len(t, result.Errors(), 2)
	assert.ErrorContains(t, result.Error(), "first")
	assert.ErrorContains(t, result.Error(), "second")
}

func TestApplication_DispatchRecoversFromPanic(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Twice()

	app := NewApplication(mockQueue)

	next := &recordingListener{signature: "next"}
	assert.NoError(t, app.Listen(event.OnName("user.created", &recordingListener{signature: "panicking", panics: true})))
	assert.NoError(t, app.Listen(event.OnName("user.created", next)))

	result := app.DispatchName("user.created")

	// The panicking listener fails on its own, the next one still runs.
	assert.Len(t, next.events, 1)
	assert.True(t, result.Failed())
	assert.EqualError(t, result.Error(), errors.EventListenerPanic.Args("user.created", "listener panicked").Error())
}

func TestApplication_DispatchQueuedListener(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockPendingJob := mocksqueue.NewPendingJob(t)
	listener := &recordingListener{
		signature: "queued",
		options:   event.Queue{Enable: true, Connection: "redis", Queue: "events"},
	}

	mockQueue.EXPECT().Register(mock.Anything).Once()
	// The event name leads the payload, the serialized event follows it. A name
	// dispatch carries no value, so the event slot stays empty.
	mockQueue.EXPECT().Job(mock.Anything, []queue.Arg{
		{Type: "string", Value: "user.created"},
		{Type: "string", Value: ""},
		{Type: "string", Value: "goravel"},
	}).Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().OnConnection("redis").Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().OnQueue("events").Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().Dispatch().Return(nil).Once()

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.OnName("user.created", listener)))

	result := app.DispatchName("user.created", []event.Arg{{Type: "string", Value: "goravel"}})

	assert.False(t, result.Failed())
	// The listener was queued, not called in process.
	assert.Nil(t, listener.events)
}

func TestApplication_DispatchQueuesAValueListenerWithTheSerializedEvent(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockPendingJob := mocksqueue.NewPendingJob(t)

	mockQueue.EXPECT().Register(mock.Anything).Once()
	mockQueue.EXPECT().Job(mock.Anything, []queue.Arg{
		{Type: "string", Value: "github.com/goravel/framework/event.valueEvent"},
		{Type: "string", Value: `{"ID":7}`},
	}).Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().Dispatch().Return(nil).Once()

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.On(&valueEvent{}, &recordingListener{
		signature: "queued",
		options:   event.Queue{Enable: true},
	})))

	assert.False(t, app.Dispatch(&valueEvent{ID: 7}).Failed())
}

func TestApplication_DispatchGivesANameRegistrationTheName(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockPendingJob := mocksqueue.NewPendingJob(t)

	const name = "github.com/goravel/framework/event.valueEvent"

	queued := &recordingListener{signature: "queued", options: event.Queue{Enable: true}}
	inProcess := &recordingListener{signature: "sync"}

	mockQueue.EXPECT().Register(mock.Anything).Twice()
	// The registration named no value, so the payload carries no event for the
	// worker to rebuild.
	mockQueue.EXPECT().Job(mock.Anything, []queue.Arg{
		{Type: "string", Value: name},
		{Type: "string", Value: ""},
	}).Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().Dispatch().Return(nil).Once()

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.OnName(name, queued)))
	assert.NoError(t, app.Listen(event.OnName(name, inProcess)))

	assert.False(t, app.Dispatch(&valueEvent{ID: 7}).Failed())
	// The value reaches neither path: the registration named no event.
	assert.Equal(t, []any{name}, inProcess.events)
	assert.Nil(t, queued.events)
}

func TestApplication_DispatchQueuedListenerError(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockPendingJob := mocksqueue.NewPendingJob(t)

	mockQueue.EXPECT().Register(mock.Anything).Once()
	mockQueue.EXPECT().Job(mock.Anything, []queue.Arg{
		{Type: "string", Value: "user.created"},
		{Type: "string", Value: ""},
	}).Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().Dispatch().Return(errors.New("queue error")).Once()

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.OnName("user.created", &recordingListener{
		signature: "queued",
		options:   event.Queue{Enable: true},
	})))

	assert.EqualError(t, app.DispatchName("user.created").Error(), "queue error")
}

func TestApplication_DispatchSyncListenerSkipsTheQueue(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Once()

	listener := &recordingListener{signature: "sync"}
	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.OnName("user.created", listener)))

	assert.False(t, app.DispatchName("user.created", []event.Arg{{Type: "string", Value: "goravel"}}).Failed())
	assert.Equal(t, []any{"user.created"}, listener.events)
	assert.Equal(t, [][]any{{"goravel"}}, listener.args)
}

func TestApplication_DispatchListenerRegisteredThroughRegister(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	listener := &recordingListener{signature: "registered"}

	mockQueue.EXPECT().Register(mock.Anything).Once()

	app := NewApplication(mockQueue)
	app.Register(map[event.Event][]event.Listener{
		&userCreated{}: {listener},
	})

	// A listener registered through the deprecated Register is reached by
	// Dispatch, and runs in process because it doesn't enable queueing.
	assert.False(t, app.Dispatch(&userCreated{}, []event.Arg{{Type: "string", Value: "goravel"}}).Failed())
	assert.Equal(t, []any{&userCreated{}}, listener.events)
	assert.Equal(t, [][]any{{"goravel"}}, listener.args)
}

func TestApplication_DispatchConcurrently(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Times(10)

	app := NewApplication(mockQueue)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)

		go func() {
			defer wg.Done()

			// The queue resolves a job by its signature, so each listener needs
			// its own.
			listener := &recordingListener{signature: strconv.Itoa(i)}
			assert.NoError(t, app.Listen(event.OnName("user.*", listener)))
		}()
		go func() {
			defer wg.Done()

			app.DispatchName("user.created")
		}()
	}

	wg.Wait()
}

func TestApplication_DispatchAfterRegisterKeepsListenRegistrations(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	legacy := &recordingListener{signature: "registered"}

	mockQueue.EXPECT().Register(mock.Anything).Twice()

	app := NewApplication(mockQueue)

	var closureCalls int
	assert.NoError(t, app.Listen(event.Func(&userCreated{}, func(evt any, args ...any) error {
		closureCalls++

		return nil
	})))

	// Register overwrites its own listeners, twice over, but never the ones
	// registered through Listen.
	app.Register(map[event.Event][]event.Listener{&userCreated{}: {legacy}})
	app.Register(map[event.Event][]event.Listener{&userCreated{}: {legacy}})

	assert.False(t, app.Dispatch(&userCreated{}, nil).Failed())
	assert.Equal(t, 1, closureCalls)
	assert.Len(t, app.listeners["github.com/goravel/framework/event.userCreated"], 2)
}

func TestApplication_DispatchRunsEventHandleOnce(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var received []any
	assert.NoError(t, app.Listen(event.Func(&transformingEvent{}, func(evt any, args ...any) error {
		received = args

		return nil
	})))

	// The event prepares the payload before the listeners see it, exactly as the
	// deprecated Task has always done.
	result := app.Dispatch(&transformingEvent{}, []event.Arg{{Type: "string", Value: "goravel"}})

	assert.False(t, result.Failed())
	assert.Equal(t, []any{"goravel!"}, received)
}

func TestApplication_DispatchEventHandleErrorShortCircuits(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var called bool
	assert.NoError(t, app.Listen(event.Func(&TestEventHandleError{}, func(evt any, args ...any) error {
		called = true

		return nil
	})))

	result := app.Dispatch(&TestEventHandleError{}, nil)

	assert.False(t, called, "listeners must not run on a partial payload")
	assert.True(t, result.Failed())
	assert.EqualError(t, result.Error(), "some errors")
}

func TestApplication_DispatchWithoutListenersSkipsEventHandle(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	// TestEventHandleError always fails, a no-op dispatch must not run it.
	assert.False(t, app.Dispatch(&TestEventHandleError{}, nil).Failed())
}

func TestApplication_DispatchWildcardOrderIsRegistrationOrder(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var order []string
	listen := func(pattern, name string) {
		l, err := newFuncListener(func(evt any, args ...any) error {
			order = append(order, name)

			return nil
		}, nil)
		assert.NoError(t, err)
		assert.NoError(t, app.addListener(pattern, l))
	}

	listen("user.*", "A")
	listen("*.created", "B")
	listen("user.*", "C")

	assert.False(t, app.DispatchName("user.created").Failed())
	assert.Equal(t, []string{"A", "B", "C"}, order, "listeners must fire in registration order")
}

func TestQueueJobRecoversFromPanic(t *testing.T) {
	// A panic in a queue worker must fail the job, not take the process down.
	job := newQueueJob(&recordingListener{signature: "panicking", panics: true}, nil, newEventTypeRegistry())

	err := job.Handle("user.created", "")

	assert.EqualError(t, err, errors.EventListenerPanic.Args("panicking", "listener panicked").Error())
}

func TestQueueJobRejectsANonStringEvent(t *testing.T) {
	job := newQueueJob(&recordingListener{signature: "queued"}, nil, newEventTypeRegistry())

	assert.EqualError(t, job.Handle(), errors.EventQueueMissingEvent.Args("queued").Error())
	assert.EqualError(t, job.Handle(42), errors.EventQueueMissingEvent.Args("queued").Error())
}

func TestQueueJobRejectsACorruptEvent(t *testing.T) {
	tests := []struct {
		name    string
		payload any
		reason  string
	}{
		{name: "EventSlotIsNotAString", payload: 42, reason: "the event slot is not a string"},
		{name: "EventTypeIsNotRegistered", payload: `{"ID":7}`, reason: "the event type is not registered"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			job := newQueueJob(&recordingListener{signature: "queued"}, nil, newEventTypeRegistry())

			err := job.Handle("github.com/goravel/framework/event.valueEvent", test.payload)

			assert.EqualError(t, err, errors.EventQueueCorruptEvent.Args("queued", test.reason).Error())
		})
	}
}

func TestQueueJobRebuildsTheEvent(t *testing.T) {
	tests := []struct {
		name  string
		bound event.Event
		want  any
	}{
		{name: "Pointer", bound: &valueEvent{}, want: &valueEvent{ID: 7}},
		{name: "Value", bound: valueReceiverEvent{}, want: valueReceiverEvent{ID: 7}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			eventName, err := getEventName(test.bound)
			assert.NoError(t, err)

			listener := &recordingListener{signature: "queued"}
			job := newQueueJob(listener, test.bound, newEventTypeRegistry())

			assert.NoError(t, job.Handle(eventName, `{"ID":7}`))
			assert.Equal(t, []any{test.want}, listener.events)
		})
	}
}

// valueEvent carries an exported field, so a queue round trip is visible.
type valueEvent struct {
	ID int
}

func (r *valueEvent) Handle(args []event.Arg) ([]event.Arg, error) {
	return args, nil
}

// valueReceiverEvent is registered as a value, so the worker must hand back a
// value rather than a pointer.
type valueReceiverEvent struct {
	ID int
}

func (r valueReceiverEvent) Handle(args []event.Arg) ([]event.Arg, error) {
	return args, nil
}

// chanEvent carries a field the JSON encoder refuses, so it can not be queued.
type chanEvent struct {
	Ch chan int
}

func (r *chanEvent) Handle(args []event.Arg) ([]event.Arg, error) {
	return args, nil
}

func TestApplication_DispatchRejectsAnEventTheQueueCanNotCopy(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Once()

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.On(&chanEvent{}, &recordingListener{
		signature: "queued",
		options:   event.Queue{Enable: true},
	})))

	result := app.Dispatch(&chanEvent{Ch: make(chan int)})

	assert.True(t, result.Failed())
	assert.ErrorIs(t, result.Error(), errors.EventQueueEventNotJSON)
}

type panickingEvent struct{}

func (r *panickingEvent) Handle(args []event.Arg) ([]event.Arg, error) {
	panic("event panicked")
}

func TestApplication_DispatchRecoversFromAPanickingEvent(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var called bool
	assert.NoError(t, app.Listen(event.Func(&panickingEvent{}, func(evt any, args ...any) error {
		called = true

		return nil
	})))

	name, err := getEventName(&panickingEvent{})
	assert.NoError(t, err)

	result := app.Dispatch(&panickingEvent{}, nil)

	assert.False(t, called, "listeners must not run on a payload that was never prepared")
	assert.True(t, result.Failed())
	assert.EqualError(t, result.Error(), errors.EventHandlePanic.Args(name, "event panicked").Error())
}

func TestTaskDispatchRecoversFromAPanickingEvent(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	name, err := getEventName(&panickingEvent{})
	assert.NoError(t, err)

	task := NewTask(mockQueue, nil, &panickingEvent{}, []event.Listener{&TestListener{}})

	assert.EqualError(t, task.Dispatch(), errors.EventHandlePanic.Args(name, "event panicked").Error())
}

func TestApplication_JobReachesListenersRegisteredThroughListen(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Once()

	listener := &recordingListener{signature: "listened"}
	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.On(&userCreated{}, listener)))

	// Job used to look its listeners up in the map Register writes, so a listener
	// added through Listen was invisible to it.
	assert.NoError(t, app.Job(&userCreated{}, []event.Arg{{Type: "string", Value: "goravel"}}).Dispatch())
	assert.Equal(t, [][]any{{"goravel"}}, listener.args)
}

func TestApplication_JobReachesAFreshInstanceOfARegisteredEvent(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Once()

	listener := &recordingListener{signature: "registered"}
	app := NewApplication(mockQueue)
	app.Register(map[event.Event][]event.Listener{
		&identifiedEvent{id: 1}: {listener},
	})

	// The listeners are found by event name now, the old map lookup was keyed by
	// the identity of the value, so a fresh instance of an event with a field
	// found nothing.
	assert.NoError(t, app.Job(&identifiedEvent{id: 2}, nil).Dispatch())
	assert.Len(t, listener.args, 1)
}

func TestApplication_DispatchQueuesAListenerRegisteredThroughRegister(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockPendingJob := mocksqueue.NewPendingJob(t)
	listener := &recordingListener{
		signature: "registered",
		options:   event.Queue{Enable: true},
	}

	name, err := getEventName(&userCreated{})
	assert.NoError(t, err)

	mockQueue.EXPECT().Register(mock.Anything).Once()
	mockQueue.EXPECT().Job(mock.Anything, []queue.Arg{
		{Type: "string", Value: name},
		{Type: "string", Value: "{}"},
		{Type: "string", Value: "goravel"},
	}).Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().Dispatch().Return(nil).Once()

	app := NewApplication(mockQueue)
	app.Register(map[event.Event][]event.Listener{&userCreated{}: {listener}})

	assert.False(t, app.Dispatch(&userCreated{}, []event.Arg{{Type: "string", Value: "goravel"}}).Failed())
	assert.Nil(t, listener.events, "the listener was queued, not run in process")
}

func TestApplication_DispatchQueuesAWildcardListenerWithTheMatchedName(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockPendingJob := mocksqueue.NewPendingJob(t)

	mockQueue.EXPECT().Register(mock.Anything).Once()
	// The pattern is what the listener was registered on, the queue must carry
	// the name of the event that actually matched. A wildcard matches names, so
	// its event slot stays empty.
	mockQueue.EXPECT().Job(mock.Anything, []queue.Arg{
		{Type: "string", Value: "user.created"},
		{Type: "string", Value: ""},
	}).Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().Dispatch().Return(nil).Once()

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.OnName("user.*", &recordingListener{
		signature: "audit",
		options:   event.Queue{Enable: true},
	})))

	assert.False(t, app.DispatchName("user.created").Failed())
}
