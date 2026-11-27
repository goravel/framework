package testing

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	mocksconsole "github.com/goravel/framework/mocks/console"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	mocksroute "github.com/goravel/framework/mocks/route"
	mockssession "github.com/goravel/framework/mocks/session"
)

type TestCaseSuite struct {
	suite.Suite
	mockApp     *mocksfoundation.Application
	mockArtisan *mocksconsole.Artisan
	testCase    *TestCase
}

func TestTestCaseSuite(t *testing.T) {
	suite.Run(t, new(TestCaseSuite))
}

// SetupTest will run before each test in the suite.
func (s *TestCaseSuite) SetupTest() {
	s.mockApp = mocksfoundation.NewApplication(s.T())
	s.mockArtisan = mocksconsole.NewArtisan(s.T())
	s.testCase = &TestCase{}
	useRegisteredApp(s.T(), s.mockApp)
}

func (s *TestCaseSuite) TestHttp() {
	s.mockApp.EXPECT().MakeRoute().Return(mocksroute.NewRoute(s.T())).Once()
	s.mockApp.EXPECT().MakeSession().Return(mockssession.NewManager(s.T())).Once()

	s.NotNil(s.testCase.Http(s.T()))
}

func (s *TestCaseSuite) TestSeed() {
	s.mockApp.EXPECT().MakeArtisan().Return(s.mockArtisan).Times(3)

	s.mockArtisan.On("Call", "--no-ansi db:seed").Return(nil).Once()
	s.testCase.Seed()

	s.mockArtisan.On("Call", "--no-ansi db:seed --seeder mock").Return(nil).Once()
	s.testCase.Seed(&MockSeeder{})

	s.Panics(func() {
		s.mockArtisan.On("Call", "--no-ansi db:seed").Return(assert.AnError).Once()
		s.testCase.Seed()
	})
}

func (s *TestCaseSuite) TestRefreshDatabase() {
	s.mockApp.EXPECT().MakeArtisan().Return(s.mockArtisan).Times(2)

	s.mockArtisan.On("Call", "--no-ansi migrate:refresh").Return(nil).Once()
	s.testCase.RefreshDatabase()

	s.Panics(func() {
		s.mockArtisan.On("Call", "--no-ansi migrate:refresh").Return(assert.AnError).Once()
		s.testCase.RefreshDatabase()
	})
}

type MockSeeder struct{}

func (m *MockSeeder) Signature() string {
	return "mock"
}

func (m *MockSeeder) Run() error {
	return nil
}
