package event

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/goravel/framework/contracts/event"
	"github.com/goravel/framework/contracts/queue"
	mocksevent "github.com/goravel/framework/mocks/event"
	mocksqueue "github.com/goravel/framework/mocks/queue"
)

func TestApplication_Register(t *testing.T) {
	var (
		mockQueue *mocksqueue.Queue
	)

	tests := []struct {
		name   string
		events func() map[event.Event][]event.Listener
	}{
		{
			name: "MultipleEvents",
			events: func() map[event.Event][]event.Listener {
				event1 := mocksevent.NewEvent(t)
				event2 := mocksevent.NewEvent(t)
				listener1 := mocksevent.NewListener(t)
				listener1.EXPECT().Signature().Return("listener1").Maybe()
				listener2 := mocksevent.NewListener(t)
				listener2.EXPECT().Signature().Return("listener2").Maybe()

				// The listeners are wrapped, so that the queue, whose jobs take
				// only the arguments, can carry the event name as the first one.
				// The wrapped jobs are deduplicated by signature.
				mockQueue.EXPECT().Register(mock.MatchedBy(func(jobs []queue.Job) bool {
					return assert.Len(t, jobs, 2)
				})).Once()

				return map[event.Event][]event.Listener{
					event1: {
						listener1,
						listener2,
					},
					event2: {
						listener2,
					},
				}
			},
		},
		{
			name: "NoEvents",
			events: func() map[event.Event][]event.Listener {
				mockQueue.EXPECT().Register([]queue.Job(nil)).Once()

				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockQueue = mocksqueue.NewQueue(t)
			app := NewApplication(mockQueue)

			events := tt.events()
			app.Register(events)

			assert.Equal(t, len(events), len(app.GetEvents()))
			for e, listeners := range events {
				assert.ElementsMatch(t, listeners, app.GetEvents()[e])
			}
		})
	}
}

func TestApplication_GetEventsReturnsACopy(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	mockQueue.EXPECT().Register(mock.Anything).Once()

	listener := &TestListener{}
	app := NewApplication(mockQueue)
	app.Register(map[event.Event][]event.Listener{
		&TestEvent{}: {listener},
	})

	events := app.GetEvents()
	for e := range events {
		events[e] = nil
	}

	// Mutating the returned map must not affect the registered events.
	for _, listeners := range app.GetEvents() {
		assert.Equal(t, []event.Listener{listener}, listeners)
	}
}

func TestApplication_RegisterDoesNotOverwriteAnotherListenersQueueClaim(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	first := &recordingListener{signature: "sig"}
	second := &recordingListener{
		signature: "sig",
		options:   event.Queue{Enable: true},
	}

	mockQueue.EXPECT().Register(mock.MatchedBy(func(jobs []queue.Job) bool {
		return len(jobs) == 1
	})).Once()
	mockQueue.EXPECT().Register([]queue.Job(nil)).Once()

	app := NewApplication(mockQueue)
	assert.NoError(t, app.Listen(event.On(event.Name("user.created"), first)))
	claimed := app.registered["sig"]

	app.Register(map[event.Event][]event.Listener{
		&userUpdated{}: {second},
	})

	assert.Equal(t, claimed, app.registered["sig"])
	assert.False(t, app.Dispatch(event.Of(&userUpdated{}), nil).Failed())
	assert.Equal(t, []any{"github.com/goravel/framework/event.userUpdated"}, second.events)
}

func TestApplication_RegisterThenListenWithTheSameListenerRegistersTheJobOnce(t *testing.T) {
	mockQueue := mocksqueue.NewQueue(t)
	listener := &recordingListener{signature: "sig"}

	mockQueue.EXPECT().Register(mock.MatchedBy(func(jobs []queue.Job) bool {
		return len(jobs) == 1
	})).Once()

	app := NewApplication(mockQueue)
	app.Register(map[event.Event][]event.Listener{
		&userCreated{}: {listener},
	})

	assert.NoError(t, app.Listen(event.On(event.Name("user.updated"), listener)))
	assert.Equal(t, listenerIdentity(listener), app.registered["sig"])
	assert.Len(t, app.listeners["user.updated"], 1)
}

// identifiedEvent carries a field, so two instances are distinct values and the
// old identity keyed lookup could not find one from the other.
type identifiedEvent struct {
	id int
}

func (r *identifiedEvent) Handle(args []event.Arg) ([]event.Arg, error) {
	return args, nil
}
