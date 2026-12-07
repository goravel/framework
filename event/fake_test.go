package event

import (
	"reflect"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/goravel/framework/contracts/event"
	mocksqueue "github.com/goravel/framework/mocks/queue"
)

func TestFake_RecordsInsteadOfCallingListeners(t *testing.T) {
	app := newFakeTestApp(t)
	listener := &recordingListener{signature: "listener"}
	assert.NoError(t, app.Listen(event.On(event.Of(&userCreated{}), listener)))

	fake := app.Fake()
	evt := &userCreated{}
	result := app.Dispatch(event.Of(evt), event.Arg{Type: "string", Value: "goravel"})

	assert.False(t, result.Failed())
	assert.Empty(t, listener.args)
	assert.True(t, fake.AssertDispatched(event.Of(&userCreated{})))
	assert.True(t, fake.AssertDispatched(event.Of((*userCreated)(nil)), func(dispatched event.Dispatched) bool {
		return dispatched.Target().Event() == evt && dispatched.HasArg("goravel")
	}))
	assert.False(t, fake.AssertDispatched(event.Of(&userCreated{}), func(dispatched event.Dispatched) bool {
		return dispatched.HasArg("other")
	}))
	assert.True(t, fake.AssertNotDispatched(event.Of(&userUpdated{})))
	assert.False(t, fake.AssertNotDispatched(event.Of(&userCreated{})))
	assert.True(t, fake.AssertDispatchedTimes(event.Of(&userCreated{}), 1))
	assert.False(t, fake.AssertDispatchedTimes(event.Of(&userCreated{}), 0))
	assert.False(t, fake.AssertDispatchedTimes(event.Of(&userCreated{}), 2))
	assert.False(t, fake.AssertNothingDispatched())

	dispatched := fake.Dispatched(event.Of(&userCreated{}))
	assert.Len(t, dispatched, 1)
	assert.Equal(t, typeName(reflect.TypeOf(evt)), dispatched[0].Name())
	assert.Equal(t, []event.Arg{{Type: "string", Value: "goravel"}}, dispatched[0].Args())
	assert.Equal(t, "goravel", dispatched[0].Arg(0))
	assert.Nil(t, dispatched[0].Arg(1))
}

func TestFake_DoesNotRunEventHandle(t *testing.T) {
	app := newFakeTestApp(t)
	assert.NoError(t, app.Listen(event.On(event.Of(&panickingEvent{}), &recordingListener{signature: "listener"})))

	fake := app.Fake()

	assert.False(t, app.Dispatch(event.Of(&panickingEvent{})).Failed())
	assert.True(t, fake.AssertDispatched(event.Of(&panickingEvent{})))
}

func TestFake_RecordsEventsWithoutListeners(t *testing.T) {
	app := newFakeTestApp(t)
	fake := app.Fake()

	app.Dispatch(event.Name("app.started"))

	assert.True(t, fake.AssertDispatched(event.Name("app.started")))
}

func TestFake_OnlyTheGivenEvents(t *testing.T) {
	app := newFakeTestApp(t)
	created := &recordingListener{signature: "created"}
	updated := &recordingListener{signature: "updated"}
	assert.NoError(t, app.Listen(event.On(event.Of(&userCreated{}), created)))
	assert.NoError(t, app.Listen(event.On(event.Of(&userUpdated{}), updated)))
	assert.NoError(t, app.Listen(event.On(event.Name("order.shipped"), &recordingListener{signature: "shipped"})))

	fake := app.Fake(event.Of(&userCreated{}), event.Name("order.*"))

	app.Dispatch(event.Of(&userCreated{}))
	app.Dispatch(event.Of(&userUpdated{}))
	app.Dispatch(event.Name("order.shipped"))

	assert.Empty(t, created.args)
	assert.Len(t, updated.args, 1)
	assert.True(t, fake.AssertDispatched(event.Of(&userCreated{})))
	assert.True(t, fake.AssertDispatched(event.Name("order.shipped")))
	// Events that are not faked reach their listeners and are not recorded.
	assert.True(t, fake.AssertNotDispatched(event.Of(&userUpdated{})))
}

func TestFake_InvalidEventFakesNothing(t *testing.T) {
	app := newFakeTestApp(t)
	listener := &recordingListener{signature: "listener"}
	assert.NoError(t, app.Listen(event.On(event.Of(&userCreated{}), listener)))

	fake := app.Fake(event.Of(nil))
	app.Dispatch(event.Of(&userCreated{}))

	assert.Len(t, listener.args, 1)
	assert.True(t, fake.AssertNothingDispatched())
}

func TestFake_WildcardLookup(t *testing.T) {
	app := newFakeTestApp(t)
	fake := app.Fake()

	app.Dispatch(event.Name("user.created"))
	app.Dispatch(event.Name("user.deleted"))
	app.Dispatch(event.Name("order.shipped"))

	assert.Len(t, fake.Dispatched(event.Name("user.*")), 2)
	assert.True(t, fake.AssertDispatchedTimes(event.Name("*"), 3))
	assert.Empty(t, fake.Dispatched(event.Of(nil)))
	assert.False(t, fake.AssertDispatched(event.Of(nil)))
}

func TestFake_CallingFakeAgainKeepsTheRecords(t *testing.T) {
	app := newFakeTestApp(t)
	listener := &recordingListener{signature: "listener"}
	assert.NoError(t, app.Listen(event.On(event.Of(&userCreated{}), listener)))

	fake := app.Fake()
	app.Dispatch(event.Of(&userCreated{}))

	// The faked events are replaced, so userCreated reaches its listener again.
	assert.Same(t, fake, app.Fake(event.Of(&userUpdated{})))
	app.Dispatch(event.Of(&userCreated{}))

	assert.Len(t, listener.args, 1)
	assert.True(t, fake.AssertDispatchedTimes(event.Of(&userCreated{}), 1))
}

func TestFake_Reset(t *testing.T) {
	app := newFakeTestApp(t)
	listener := &recordingListener{signature: "listener"}
	assert.NoError(t, app.Listen(event.On(event.Of(&userCreated{}), listener)))

	fake := app.Fake()
	app.Dispatch(event.Of(&userCreated{}))
	fake.Reset()

	assert.True(t, fake.AssertNothingDispatched())

	app.Dispatch(event.Of(&userCreated{}))

	assert.Len(t, listener.args, 1)
	assert.True(t, fake.AssertNothingDispatched())
}

func TestFake_Job(t *testing.T) {
	app := newFakeTestApp(t)
	listener := &recordingListener{signature: "listener"}
	assert.NoError(t, app.Listen(event.On(event.Of(&userCreated{}), listener)))

	task := app.Job(&userCreated{}, []event.Arg{{Type: "string", Value: "goravel"}})

	// Whether the event is faked is decided when the task is dispatched.
	fake := app.Fake()
	assert.NoError(t, task.Dispatch())

	assert.Empty(t, listener.args)
	assert.True(t, fake.AssertDispatched(event.Of(&userCreated{}), func(dispatched event.Dispatched) bool {
		return dispatched.HasArg("goravel")
	}))

	fake.Reset()
	assert.NoError(t, task.Dispatch())
	assert.Len(t, listener.args, 1)
}

func TestFake_NewTaskIsNotFaked(t *testing.T) {
	app := newFakeTestApp(t)
	fake := app.Fake()
	listener := &recordingListener{signature: "listener"}

	// A task built by hand belongs to no Application, so no fake sees it.
	assert.NoError(t, NewTask(nil, nil, &userCreated{}, []event.Listener{listener}).Dispatch())

	assert.Len(t, listener.args, 1)
	assert.True(t, fake.AssertNothingDispatched())
}

func TestFake_AssertListening(t *testing.T) {
	app := newFakeTestApp(t)
	listener := &recordingListener{signature: "created"}
	assert.NoError(t, app.Listen(event.On(event.Of(&userCreated{}), listener)))
	assert.NoError(t, app.Listen(event.On(event.Name("user.*"), &recordingListener{signature: "wildcard"})))
	assert.NoError(t, app.Listen(event.OnFunc(event.Name("user.deleted"), func(evt any, args ...any) error { return nil })))

	fake := app.Fake()

	assert.True(t, fake.AssertListening(event.Of(&userCreated{}), listener))
	assert.True(t, fake.AssertListeningSignature(event.Of((*userCreated)(nil)), "created"))
	assert.True(t, fake.AssertListeningSignature(event.Name("user.deleted"), "wildcard"))
	assert.False(t, fake.AssertListening(event.Of(&userUpdated{}), listener))
	assert.False(t, fake.AssertListeningSignature(event.Name("user.deleted"), ""))
	assert.False(t, fake.AssertListening(event.Of(nil), listener))
	assert.False(t, fake.AssertListening(event.Of(&userCreated{}), (*recordingListener)(nil)))
	assert.False(t, fake.AssertListening(event.Of(&userCreated{}), nil))
}

func TestFake_RecordsAreCopies(t *testing.T) {
	app := newFakeTestApp(t)
	fake := app.Fake()

	args := []event.Arg{{Type: "string", Value: "goravel"}}
	app.Dispatch(event.Name("app.started"), args...)
	args[0].Value = "changed"

	dispatched := fake.Dispatched(event.Name("app.started"))
	dispatched[0].Args()[0].Value = "changed"

	assert.True(t, fake.AssertDispatched(event.Name("app.started"), func(dispatched event.Dispatched) bool {
		return dispatched.HasArg("goravel")
	}))
}

func TestFake_FiltersMayCallTheFake(t *testing.T) {
	app := newFakeTestApp(t)
	fake := app.Fake()
	app.Dispatch(event.Name("app.started"))

	assert.True(t, fake.AssertDispatched(event.Name("app.started"), func(event.Dispatched) bool {
		return fake.AssertDispatchedTimes(event.Name("app.started"), 1)
	}))
}

func TestFake_Concurrent(t *testing.T) {
	app := newFakeTestApp(t)
	fake := app.Fake()

	var wg sync.WaitGroup
	for range 50 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			app.Dispatch(event.Name("app.started"))
		}()
		go func() {
			defer wg.Done()
			fake.Dispatched(event.Name("app.started"))
		}()
	}
	wg.Wait()

	assert.True(t, fake.AssertDispatchedTimes(event.Name("app.started"), 50))
}

func TestDispatched_HasArgComparesUncomparableValues(t *testing.T) {
	dispatched := &dispatched{args: []event.Arg{{Value: []string{"a"}}}}

	assert.True(t, dispatched.HasArg([]string{"a"}))
	assert.False(t, dispatched.HasArg([]string{"b"}))
	assert.Nil(t, dispatched.Arg(-1))
}

// newFakeTestApp lets the listeners register their queue jobs, which every
// Listen with a Listener does.
func newFakeTestApp(t *testing.T) *Application {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Maybe()

	return NewApplication(mockQueue)
}
