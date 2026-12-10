package event

import (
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
	assert.NoError(t, app.Listen(event.OnFunc(event.Of(&userCreated{}), func(evt any, args ...any) error {
		received = append(received, evt, args)

		return nil
	})))

	evt := &userCreated{}
	result := app.Dispatch(event.Of(evt), []event.Arg{{Type: "string", Value: "goravel"}})

	assert.False(t, result.Failed())
	assert.NoError(t, result.Error())
	assert.Equal(t, []any{evt, []any{"goravel"}}, received)
}

func TestApplication_DispatchWithoutPayload(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var received []any
	assert.NoError(t, app.Listen(event.OnFunc(event.Name("app.started"), func(evt any, args ...any) error {
		received = append(received, evt, args)

		return nil
	})))

	assert.False(t, app.DispatchName("app.started").Failed())
	assert.Equal(t, []any{"app.started", []any{}}, received)
}

func TestApplication_DispatchName(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var received []any
	assert.NoError(t, app.Listen(event.OnFunc(event.Name("app.started"), func(evt any, args ...any) error {
		received = append(received, evt, args)

		return nil
	})))

	assert.False(t, app.DispatchName("app.started").Failed())
	assert.Equal(t, []any{"app.started", []any{}}, received)
}

func TestApplication_DispatchNameEmpty(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	result := app.DispatchName("")

	assert.True(t, result.Failed())
	assert.EqualError(t, result.Error(), errors.EventTargetEmpty.Error())
}

func TestApplication_DispatchNameMatchesDispatchWithNil(t *testing.T) {
	app := newFakeTestApp(t)
	fake := app.Fake()

	app.DispatchName("order.shipped")
	app.Dispatch(event.Name("order.shipped"), nil)

	assert.True(t, fake.AssertDispatchedTimes(event.Name("order.shipped"), 2))

	records := fake.Dispatched(event.Name("order.shipped"))
	assert.Empty(t, records[0].Args())
	assert.Empty(t, records[1].Args())
}

func TestApplication_DispatchWildcard(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var received []any
	assert.NoError(t, app.Listen(event.OnFunc(event.Name("user.*"), func(evt any, args ...any) error {
		received = append(received, evt)

		return nil
	})))
	assert.NoError(t, app.Listen(event.OnFunc(event.Name("github.com/goravel/framework/event.*"), func(evt any, args ...any) error {
		received = append(received, evt)

		return nil
	})))

	assert.False(t, app.DispatchName("user.created").Failed())
	assert.False(t, app.DispatchName("user.updated").Failed())
	assert.False(t, app.DispatchName("user.created").Failed())
	assert.False(t, app.DispatchName("order.placed").Failed())
	assert.False(t, app.Dispatch(event.Of(&userCreated{}), nil).Failed())

	// Wildcard listeners receive the name of the event that matched.
	assert.Equal(t, []any{
		"user.created",
		"user.updated",
		"user.created",
		"github.com/goravel/framework/event.userCreated",
	}, received)
}

func TestApplication_DispatchMatchesAPatternRegisteredLater(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var calls int
	assert.NoError(t, app.Listen(event.OnFunc(event.Name("user.*"), func(evt any, args ...any) error {
		calls++

		return nil
	})))
	assert.False(t, app.DispatchName("user.created").Failed())

	assert.NoError(t, app.Listen(event.OnFunc(event.Name("user.cre*"), func(evt any, args ...any) error {
		calls++

		return nil
	})))
	assert.False(t, app.DispatchName("user.created").Failed())

	assert.Equal(t, 3, calls)
}

func TestApplication_DispatchTypedClosure(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var received *userCreated
	assert.NoError(t, app.Listen(event.Handle(func(evt *userCreated) error {
		received = evt

		return nil
	})))

	evt := &userCreated{}
	assert.False(t, app.Dispatch(event.Of(evt), nil).Failed())
	assert.Same(t, evt, received)
}

func TestApplication_DispatchHandlerWithMismatchedEvent(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	// The handler listens on event.userCreated, but its event is dispatched by
	// name, so it receives a string rather than the value it handles.
	assert.NoError(t, app.Listen(event.Handle(func(evt *userCreated) error { return nil })))

	name := "github.com/goravel/framework/event.userCreated"
	result := app.Dispatch(event.Name(name), nil)

	assert.True(t, result.Failed())
	assert.EqualError(t, result.Error(), errors.EventListenerTypeMismatch.Args(name, "*event.userCreated", name).Error())
}

func TestApplication_DispatchWithoutListeners(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	result := app.DispatchName("user.created")

	assert.False(t, result.Failed())
	assert.Nil(t, result.Errors())
	assert.NoError(t, result.Error())
}

func TestApplication_DispatchEmptyTarget(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	for _, target := range []event.Target{event.Target{}, event.Name("")} {
		result := app.Dispatch(target, nil)

		assert.True(t, result.Failed())
		assert.EqualError(t, result.Error(), errors.EventTargetEmpty.Error())
	}
}

func TestApplication_DispatchCollectsEveryListenerError(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var calls int
	assert.NoError(t, app.Listen(event.OnFunc(event.Name("user.created"),
		func(evt any, args ...any) error { calls++; return errors.New("first") },
		func(evt any, args ...any) error { calls++; return nil },
		func(evt any, args ...any) error { calls++; return errors.New("second") },
	)))

	result := app.DispatchName("user.created")

	assert.Equal(t, 3, calls)
	assert.True(t, result.Failed())
	assert.Len(t, result.Errors(), 2)
	assert.ErrorContains(t, result.Error(), "first")
	assert.ErrorContains(t, result.Error(), "second")
}

func TestApplication_DispatchRecoversFromPanic(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Once()

	app := NewApplication(mockQueue)

	var called bool
	assert.NoError(t, app.Listen(event.On(event.Name("user.created"), &recordingListener{signature: "panicking", panics: true})))
	assert.NoError(t, app.Listen(event.OnFunc(event.Name("user.created"), func(evt any, args ...any) error { called = true; return nil })))

	result := app.DispatchName("user.created")

	// The panicking listener fails on its own, the next one still runs.
	assert.True(t, called)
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
	// The event name travels as the first queue argument, only scalars survive
	// the queue boundary.
	mockQueue.EXPECT().Job(mock.Anything, []queue.Arg{
		{Type: "string", Value: "user.created"},
		{Type: "string", Value: "goravel"},
	}).Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().OnConnection("redis").Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().OnQueue("events").Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().Dispatch().Return(nil).Once()

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.On(event.Name("user.created"), listener)))

	result := app.Dispatch(event.Name("user.created"), []event.Arg{{Type: "string", Value: "goravel"}})

	assert.False(t, result.Failed())
	// The listener was queued, not called in process.
	assert.Nil(t, listener.events)
}

func TestApplication_DispatchQueuedListenerError(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockPendingJob := mocksqueue.NewPendingJob(t)

	mockQueue.EXPECT().Register(mock.Anything).Once()
	mockQueue.EXPECT().Job(mock.Anything, []queue.Arg{
		{Type: "string", Value: "user.created"},
	}).Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().Dispatch().Return(errors.New("queue error")).Once()

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.On(event.Name("user.created"), &recordingListener{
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
	assert.NoError(t, app.Listen(event.On(event.Name("user.created"), listener)))

	assert.False(t, app.Dispatch(event.Name("user.created"), []event.Arg{{Type: "string", Value: "goravel"}}).Failed())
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
	assert.False(t, app.Dispatch(event.Of(&userCreated{}), []event.Arg{{Type: "string", Value: "goravel"}}).Failed())
	assert.Equal(t, []any{"github.com/goravel/framework/event.userCreated"}, listener.events)
	assert.Equal(t, [][]any{{"goravel"}}, listener.args)
}

func TestApplication_DispatchConcurrently(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)

		go func() {
			defer wg.Done()

			assert.NoError(t, app.Listen(event.OnFunc(event.Name("user.*"), func(evt any, args ...any) error { return nil })))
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
	assert.NoError(t, app.Listen(event.OnFunc(event.Of(&userCreated{}), func(evt any, args ...any) error {
		closureCalls++

		return nil
	})))

	// Register overwrites its own listeners, twice over, but never the ones
	// registered through Listen.
	app.Register(map[event.Event][]event.Listener{&userCreated{}: {legacy}})
	app.Register(map[event.Event][]event.Listener{&userCreated{}: {legacy}})

	assert.False(t, app.Dispatch(event.Of(&userCreated{}), nil).Failed())
	assert.Equal(t, 1, closureCalls)
	assert.Len(t, app.listeners["github.com/goravel/framework/event.userCreated"], 2)
}

func TestApplication_DispatchRunsEventHandleOnce(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var received []any
	assert.NoError(t, app.Listen(event.OnFunc(event.Of(&transformingEvent{}), func(evt any, args ...any) error {
		received = args

		return nil
	})))

	// The event prepares the payload before the listeners see it, exactly as the
	// deprecated Task has always done.
	result := app.Dispatch(event.Of(&transformingEvent{}), []event.Arg{{Type: "string", Value: "goravel"}})

	assert.False(t, result.Failed())
	assert.Equal(t, []any{"goravel!"}, received)
}

func TestApplication_DispatchEventHandleErrorShortCircuits(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var called bool
	assert.NoError(t, app.Listen(event.OnFunc(event.Of(&TestEventHandleError{}), func(evt any, args ...any) error {
		called = true

		return nil
	})))

	result := app.Dispatch(event.Of(&TestEventHandleError{}), nil)

	assert.False(t, called, "listeners must not run on a partial payload")
	assert.True(t, result.Failed())
	assert.EqualError(t, result.Error(), "some errors")
}

func TestApplication_DispatchWithoutListenersSkipsEventHandle(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	// TestEventHandleError always fails, a no-op dispatch must not run it.
	assert.False(t, app.Dispatch(event.Of(&TestEventHandleError{}), nil).Failed())
}

func TestApplication_DispatchWildcardOrderIsRegistrationOrder(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var order []string
	listen := func(pattern, name string) {
		assert.NoError(t, app.Listen(event.OnFunc(event.Name(pattern), func(evt any, args ...any) error {
			order = append(order, name)

			return nil
		})))
	}

	listen("user.*", "A")
	listen("*.created", "B")
	listen("user.*", "C")

	assert.False(t, app.DispatchName("user.created").Failed())
	assert.Equal(t, []string{"A", "B", "C"}, order, "listeners must fire in registration order")
}

func TestQueueJobRecoversFromPanic(t *testing.T) {
	// A panic in a queue worker must fail the job, not take the process down.
	job := newQueueJob(&recordingListener{signature: "panicking", panics: true})

	err := job.Handle("user.created")

	assert.EqualError(t, err, errors.EventListenerPanic.Args("panicking", "listener panicked").Error())
}

func TestQueueJobRejectsANonStringEvent(t *testing.T) {
	job := newQueueJob(&recordingListener{signature: "queued"})

	assert.EqualError(t, job.Handle(), errors.EventQueueMissingEvent.Args("queued").Error())
	assert.EqualError(t, job.Handle(42), errors.EventQueueMissingEvent.Args("queued").Error())
}

type panickingEvent struct{}

func (r *panickingEvent) Handle(args []event.Arg) ([]event.Arg, error) {
	panic("event panicked")
}

func TestApplication_DispatchRecoversFromAPanickingEvent(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var called bool
	assert.NoError(t, app.Listen(event.OnFunc(event.Of(&panickingEvent{}), func(evt any, args ...any) error {
		called = true

		return nil
	})))

	name, err := getEventName(&panickingEvent{})
	assert.NoError(t, err)

	result := app.Dispatch(event.Of(&panickingEvent{}), nil)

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
	assert.NoError(t, app.Listen(event.On(event.Of(&userCreated{}), listener)))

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
		{Type: "string", Value: "goravel"},
	}).Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().Dispatch().Return(nil).Once()

	app := NewApplication(mockQueue)
	app.Register(map[event.Event][]event.Listener{&userCreated{}: {listener}})

	assert.False(t, app.Dispatch(event.Of(&userCreated{}), []event.Arg{{Type: "string", Value: "goravel"}}).Failed())
	assert.Nil(t, listener.events, "the listener was queued, not run in process")
}

func TestApplication_DispatchQueuesAWildcardListenerWithTheMatchedName(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockPendingJob := mocksqueue.NewPendingJob(t)

	mockQueue.EXPECT().Register(mock.Anything).Once()
	// The pattern is what the listener was registered on, the queue must carry
	// the name of the event that actually matched.
	mockQueue.EXPECT().Job(mock.Anything, []queue.Arg{
		{Type: "string", Value: "user.created"},
	}).Return(mockPendingJob).Once()
	mockPendingJob.EXPECT().Dispatch().Return(nil).Once()

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.On(event.Name("user.*"), &recordingListener{
		signature: "audit",
		options:   event.Queue{Enable: true},
	})))

	assert.False(t, app.DispatchName("user.created").Failed())
}
