package event

import (
	stderrors "errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/goravel/framework/contracts/event"
	"github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/errors"
	mocksqueue "github.com/goravel/framework/mocks/queue"
	"github.com/goravel/framework/support/str"
)

type userCreated struct{}

func (r *userCreated) Handle(args []event.Arg) ([]event.Arg, error) {
	return args, nil
}

type userUpdated struct{}

func (r *userUpdated) Handle(args []event.Arg) ([]event.Arg, error) {
	return args, nil
}

// recordingListener is an event.Listener that records what it received.
type recordingListener struct {
	signature string
	options   event.Queue
	err       error
	panics    bool
	events    []any
	args      [][]any
}

func (r *recordingListener) Signature() string {
	return r.signature
}

func (r *recordingListener) Queue(args ...any) event.Queue {
	return r.options
}

func (r *recordingListener) Handle(event any, args ...any) error {
	if r.panics {
		panic("listener panicked")
	}

	r.events = append(r.events, event)
	r.args = append(r.args, args)

	return r.err
}

func TestApplication_Listen(t *testing.T) {
	tests := []struct {
		name        string
		setup       func(app *Application, mockQueue *mocksqueue.Queue) error
		expectedErr error
		assert      func(t *testing.T, app *Application)
	}{
		{
			name: "NameWithQueueListener",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				mockQueue.EXPECT().Register(mock.Anything).Once()

				return app.Listen(event.OnName("user.created", &recordingListener{signature: "recording"}))
			},
			assert: func(t *testing.T, app *Application) {
				assert.Len(t, app.listeners["user.created"], 1)
			},
		},
		{
			name: "QueueJobIsRegisteredOncePerListener",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				mockQueue.EXPECT().Register(mock.Anything).Once()
				listener := &recordingListener{signature: "recording"}

				if err := app.Listen(event.OnName("user.created", listener)); err != nil {
					return err
				}

				return app.Listen(event.OnName("user.updated", listener))
			},
			assert: func(t *testing.T, app *Application) {
				assert.Len(t, app.listeners["user.created"], 1)
				assert.Len(t, app.listeners["user.updated"], 1)
			},
		},
		{
			name: "DuplicateSignatureIsRejected",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				mockQueue.EXPECT().Register(mock.Anything).Once()

				// The queue resolves a job by its signature alone, so a second
				// listener claiming it would run the first listener's code.
				if err := app.Listen(event.OnName("user.created", &recordingListener{signature: "recording"})); err != nil {
					return err
				}

				return app.Listen(event.OnName("user.updated", &recordingListener{signature: "recording"}))
			},
			expectedErr: errors.EventQueueDuplicateSignature.Args("recording"),
		},
		{
			name: "MultipleListeners",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				mockQueue.EXPECT().Register(mock.Anything).Times(2)

				return app.Listen(event.OnName("user.created",
					&recordingListener{signature: "a"},
					&recordingListener{signature: "b"},
				))
			},
			assert: func(t *testing.T, app *Application) {
				assert.Len(t, app.listeners["user.created"], 2)
			},
		},
		{
			name: "ValueEvent",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				return app.Listen(event.Func(&userCreated{}, func(evt any, args ...any) error { return nil }))
			},
			assert: func(t *testing.T, app *Application) {
				assert.Len(t, app.listeners["github.com/goravel/framework/event.userCreated"], 1)
			},
		},
		{
			name: "ValueEventWithWildcard",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				mockQueue.EXPECT().Register(mock.Anything).Once()

				if err := app.Listen(event.Func(&userCreated{}, func(evt any, args ...any) error { return nil })); err != nil {
					return err
				}

				return app.Listen(event.OnName("github.com/goravel/framework/event.*", &recordingListener{signature: "wildcard"}))
			},
			assert: func(t *testing.T, app *Application) {
				assert.Len(t, app.listeners["github.com/goravel/framework/event.userCreated"], 1)
				assert.Len(t, app.wildcards, 1)
				assert.Equal(t, "github.com/goravel/framework/event.*", app.wildcards[0].pattern)
			},
		},
		{
			name: "FuncName",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				return app.Listen(event.FuncName("user.created", func(evt any, args ...any) error { return nil }))
			},
			assert: func(t *testing.T, app *Application) {
				assert.Len(t, app.listeners["user.created"], 1)
			},
		},
		{
			name: "FuncNameWildcard",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				return app.Listen(event.FuncName("user.*", func(evt any, args ...any) error { return nil }))
			},
			assert: func(t *testing.T, app *Application) {
				assert.Len(t, app.wildcards, 1)
				assert.Equal(t, "user.*", app.wildcards[0].pattern)
				assert.True(t, app.wildcards[0].listeners[0].wildcard)
			},
		},
		{
			name: "NilFunc",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				return app.Listen(event.Func(&userCreated{}, nil))
			},
			expectedErr: errors.EventInvalidListener.Args("github.com/goravel/framework/contracts/event.ListenerFunc"),
		},
		{
			name: "NameWins",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				mockQueue.EXPECT().Register(mock.Anything).Once()

				return app.Listen(event.Entry{
					Name:      "user.created",
					Event:     &userCreated{},
					Listeners: []event.Listener{&recordingListener{signature: "recording"}},
				})
			},
			assert: func(t *testing.T, app *Application) {
				assert.Len(t, app.listeners["user.created"], 1)
			},
		},
		{
			name: "Wildcard",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				mockQueue.EXPECT().Register(mock.Anything).Once()

				return app.Listen(event.OnName("user.*", &recordingListener{signature: "wildcard"}))
			},
			assert: func(t *testing.T, app *Application) {
				assert.Len(t, app.wildcards, 1)
				assert.Equal(t, "user.*", app.wildcards[0].pattern)
				assert.Len(t, app.wildcards[0].listeners, 1)
				assert.True(t, app.wildcards[0].listeners[0].wildcard)
				assert.Empty(t, app.listeners["user.*"])
			},
		},
		{
			name: "EmptyName",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				return app.Listen(event.OnName("", &recordingListener{signature: "recording"}))
			},
			expectedErr: errors.EventNameEmpty,
		},
		{
			name: "NoListeners",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				return app.Listen(event.OnName("user.created"))
			},
			expectedErr: errors.EventRegistrationNoListeners,
		},
		{
			name: "InvalidListener",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				var listener event.Listener

				return app.Listen(event.OnName("user.created", listener))
			},
			expectedErr: errors.EventInvalidListener.Args("<nil>"),
		},
		{
			// There is one listener interface now, so a listener written for the
			// deprecated Register works with Listen unchanged.
			name: "ListenerOfTheDeprecatedFlow",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				mockQueue.EXPECT().Register(mock.Anything).Once()

				return app.Listen(event.OnName("user.created", &TestListener{}))
			},
			assert: func(t *testing.T, app *Application) {
				assert.Len(t, app.listeners["user.created"], 1)
			},
		},
		{
			name: "NilPointerListener",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				var listener *recordingListener

				return app.Listen(event.OnName("user.created", listener))
			},
			expectedErr: errors.EventListenerNotPointer.Args("github.com/goravel/framework/event.recordingListener"),
		},
		{
			name: "EmptyListenerSignature",
			setup: func(app *Application, mockQueue *mocksqueue.Queue) error {
				return app.Listen(event.OnName("user.created", &recordingListener{}))
			},
			expectedErr: errors.EventListenerEmptySignature.Args("github.com/goravel/framework/event.recordingListener"),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mockQueue := mocksqueue.NewQueue(t)
			app := NewApplication(mockQueue)

			err := test.setup(app, mockQueue)

			if test.expectedErr != nil {
				assert.EqualError(t, err, test.expectedErr.Error())
				return
			}

			assert.NoError(t, err)
			test.assert(t, app)
		})
	}
}

func TestApplication_ListenCollectsEveryError(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	var nilListener *recordingListener
	entry := event.Entry{
		Name:      "user.created",
		Listeners: []event.Listener{nil, nilListener},
	}

	err := app.Listen(entry)

	// The whole entry is rejected before anything is registered.
	expected := stderrors.Join(
		errors.EventInvalidListener.Args("<nil>"),
		errors.EventListenerNotPointer.Args("github.com/goravel/framework/event.recordingListener"),
	)
	assert.EqualError(t, err, expected.Error())
	assert.Empty(t, app.listeners)
}

func TestQueueJob(t *testing.T) {
	listener := &recordingListener{signature: "recording"}
	job := newQueueJob(listener, nil, newEventTypeRegistry())

	assert.Equal(t, "recording", job.Signature())
	assert.EqualError(t, job.Handle(), errors.EventQueueMissingEvent.Args("recording").Error())

	assert.NoError(t, job.Handle("user.created", "", "first", "second"))
	assert.Equal(t, []any{"user.created"}, listener.events)
	assert.Equal(t, [][]any{{"first", "second"}}, listener.args)
}

// intEvent is an event-like value whose type is not a struct, so it can not
// name an event.
type intEvent int

func (r intEvent) Handle(args []event.Arg) ([]event.Arg, error) {
	return args, nil
}

func TestGetEventName(t *testing.T) {
	tests := []struct {
		name         string
		event        event.Event
		expectedName string
		expectedErr  error
	}{
		{name: "Pointer", event: &userCreated{}, expectedName: "github.com/goravel/framework/event.userCreated"},
		{name: "Nil", event: nil, expectedErr: errors.EventInvalidEvent.Args(nil)},
		{name: "NonStruct", event: intEvent(42), expectedErr: errors.EventInvalidEvent.Args(intEvent(42))},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			name, err := getEventName(test.event)

			if test.expectedErr != nil {
				assert.EqualError(t, err, test.expectedErr.Error())
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, test.expectedName, name)
		})
	}
}

var _ queue.Job = (*queueJob)(nil)

type transformingEvent struct{}

func (r *transformingEvent) Handle(args []event.Arg) ([]event.Arg, error) {
	transformed := make([]event.Arg, 0, len(args))
	for _, arg := range args {
		transformed = append(transformed, event.Arg{Type: arg.Type, Value: arg.Value.(string) + "!"})
	}

	return transformed, nil
}

// matchWildcard must agree with the str helper the framework already ships,
// which is what the previous implementation used.
func TestMatchWildcard(t *testing.T) {
	cases := []struct{ pattern, name string }{
		{"user.*", "user.created"},
		{"user.*", "user."},
		{"user.*", "user"},
		{"user.*", "order.created"},
		{"*.created", "user.created"},
		{"*", "anything"},
		{"*", ""},
		{"", ""},
		{"", "x"},
		{"user.created", "user.created"},
		{"user.created", "user.updated"},
		{"user.*.created", "user.admin.created"},
		{"user.*.created", "user.created"},
		{"**", "user.created"},
		{"a*b*c", "axxbyyc"},
		{"a*b*c", "abc"},
		{"a*b*c", "acb"},
		{"user.(created)", "user.(created)"},
		{"user.[a-z]+", "user.abc"},
		{"用户.*", "用户.创建"},
		{"用户.*", "订单.创建"},
	}

	for _, c := range cases {
		t.Run(c.pattern+"|"+c.name, func(t *testing.T) {
			assert.Equal(t, str.Of(c.name).Is(c.pattern), matchWildcard(c.pattern, c.name))
		})
	}
}

type valueListener struct{}

func (r valueListener) Signature() string             { return "value" }
func (r valueListener) Queue(args ...any) event.Queue { return event.Queue{} }
func (r valueListener) Handle(any, ...any) error      { return nil }

func TestApplication_ListenRejectsAValueListener(t *testing.T) {
	app := NewApplication(mocksqueue.NewQueue(t))

	// Two values of the same type share an identity, which would let one be
	// queued and the other executed under the same signature.
	err := app.Listen(event.OnName("user.created", valueListener{}))

	assert.EqualError(t, err, errors.EventListenerNotPointer.Args("github.com/goravel/framework/event.valueListener").Error())
	assert.Empty(t, app.listeners)
}
