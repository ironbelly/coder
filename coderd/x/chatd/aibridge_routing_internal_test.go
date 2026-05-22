package chatd

import (
	"database/sql"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"charm.land/fantasy"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"golang.org/x/xerrors"

	"github.com/coder/coder/v2/coderd/aibridge"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/coderd/database/dbmock"
	"github.com/coder/coder/v2/coderd/x/chatd/chatprovider"
	"github.com/coder/coder/v2/coderd/x/chatd/chattool"
)

type aibridgeTestFactory struct {
	providerID uuid.UUID
	source     aibridge.Source
	err        error
	rt         http.RoundTripper
}

func (f *aibridgeTestFactory) TransportFor(providerID uuid.UUID, source aibridge.Source) (http.RoundTripper, error) {
	f.providerID = providerID
	f.source = source
	if f.err != nil {
		return nil, f.err
	}
	return f.rt, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func aibridgeTestFactoryPointer(factory aibridge.TransportFactory) *atomic.Pointer[aibridge.TransportFactory] {
	var ptr atomic.Pointer[aibridge.TransportFactory]
	ptr.Store(&factory)
	return &ptr
}

func TestAIBridgeProviderFormatMapping(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		providerType database.AIProviderType
		wantProvider string
		wantBaseURL  string
	}{
		{name: "OpenAI", providerType: database.AiProviderTypeOpenai, wantProvider: "openai", wantBaseURL: "http://coder-aibridge/openai/v1"},
		{name: "Anthropic", providerType: database.AiProviderTypeAnthropic, wantProvider: "anthropic", wantBaseURL: "http://coder-aibridge/anthropic"},
		{name: "Bedrock", providerType: database.AiProviderTypeBedrock, wantProvider: "anthropic", wantBaseURL: "http://coder-aibridge/anthropic"},
		{name: "Google", providerType: database.AiProviderTypeGoogle, wantProvider: "openai-compat", wantBaseURL: "http://coder-aibridge/openai/v1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			provider, keys := aibridgeModelProviderInput(tt.providerType, chatprovider.ProviderAPIKeys{})
			require.Equal(t, tt.wantProvider, provider)
			require.Equal(t, tt.wantBaseURL, keys.BaseURL(provider))
			require.NotEmpty(t, keys.APIKey(provider))
		})
	}
}

func TestAIBridgeRoutingFailClosed(t *testing.T) {
	t.Parallel()

	providerID := uuid.New()
	chat := database.Chat{ID: uuid.New(), OwnerID: uuid.New()}
	route := modelRoute{AIProviderID: providerID, AIProviderType: database.AiProviderTypeOpenai, APIKeyID: "api-key-id"}

	t.Run("NilFactory", func(t *testing.T) {
		t.Parallel()
		server := &Server{aibridgeRoutingEnabled: true}
		_, _, err := server.newModelFromConfig(t.Context(), chat, "openai", "gpt-4", chatprovider.ProviderAPIKeys{}, chatprovider.UserAgent(), nil, route)
		require.ErrorContains(t, err, "transport factory")
	})

	t.Run("FactoryError", func(t *testing.T) {
		t.Parallel()
		factory := &aibridgeTestFactory{err: xerrors.New("boom")}
		server := &Server{
			aibridgeRoutingEnabled:   true,
			aibridgeTransportFactory: aibridgeTestFactoryPointer(factory),
		}
		_, _, err := server.newModelFromConfig(t.Context(), chat, "openai", "gpt-4", chatprovider.ProviderAPIKeys{}, chatprovider.UserAgent(), nil, route)
		require.ErrorContains(t, err, "boom")
	})

	t.Run("MissingAPIKeyID", func(t *testing.T) {
		t.Parallel()
		ctrl := gomock.NewController(t)
		db := dbmock.NewMockStore(ctrl)
		db.EXPECT().GetLatestChatUserMessageAPIKeyID(gomock.Any(), chat.ID).Return(sql.NullString{}, nil)
		factory := &aibridgeTestFactory{rt: roundTripFunc(func(*http.Request) (*http.Response, error) {
			t.Fatal("transport must not be used without an API key ID")
			return nil, xerrors.New("unreachable")
		})}
		server := &Server{
			db:                       db,
			aibridgeRoutingEnabled:   true,
			aibridgeTransportFactory: aibridgeTestFactoryPointer(factory),
		}
		missingKeyRoute := route
		missingKeyRoute.APIKeyID = ""
		_, _, err := server.newModelFromConfig(t.Context(), chat, "openai", "gpt-4", chatprovider.ProviderAPIKeys{}, chatprovider.UserAgent(), nil, missingKeyRoute)
		require.ErrorContains(t, err, "active turn API key ID")
	})

	t.Run("StaticModel", func(t *testing.T) {
		t.Parallel()
		server := &Server{aibridgeRoutingEnabled: true}
		_, _, err := server.newModelFromConfig(t.Context(), chat, "openai", "gpt-4", chatprovider.ProviderAPIKeys{}, chatprovider.UserAgent(), nil, modelRoute{})
		require.ErrorContains(t, err, "concrete AI provider")
	})
}

func TestAIBridgeComputerUseModelUsesRoute(t *testing.T) {
	t.Parallel()

	providerID := uuid.New()
	apiKeyID := uuid.NewString()
	factory := &aibridgeTestFactory{rt: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("computer use model construction must not send a request")
		return nil, xerrors.New("unreachable")
	})}
	server := &Server{
		aibridgeRoutingEnabled:   true,
		aibridgeTransportFactory: aibridgeTestFactoryPointer(factory),
	}
	chat := database.Chat{ID: uuid.New(), OwnerID: uuid.New()}
	provider := chattool.ComputerUseProviderOpenAI
	modelProvider, modelName, ok := chattool.DefaultComputerUseModel(provider)
	require.True(t, ok)

	model, debugEnabled, resolvedProvider, resolvedModel, err := server.resolveComputerUseModel(
		t.Context(),
		chat,
		chatprovider.ProviderAPIKeys{},
		provider,
		modelProvider,
		modelName,
		modelRoute{
			AIProviderID:   providerID,
			AIProviderType: database.AiProviderTypeOpenai,
			APIKeyID:       apiKeyID,
		},
	)
	require.NoError(t, err)
	require.NotNil(t, model)
	require.False(t, debugEnabled)
	require.Equal(t, chattool.ComputerUseProviderOpenAI, resolvedProvider)
	require.Equal(t, modelName, resolvedModel)
	require.Equal(t, providerID, factory.providerID)
	require.Equal(t, aibridge.SourceAgents, factory.source)
}

func TestAIBridgeDelegatedContextPropagation(t *testing.T) {
	t.Parallel()

	providerID := uuid.New()
	apiKeyID := uuid.NewString()
	type seenRequest struct {
		apiKeyID        string
		ok              bool
		delegatedHeader string
	}
	seen := make(chan seenRequest, 1)
	factory := &aibridgeTestFactory{rt: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		gotAPIKeyID, ok := aibridge.DelegatedAPIKeyIDFromContext(req.Context())
		seen <- seenRequest{
			apiKeyID:        gotAPIKeyID,
			ok:              ok,
			delegatedHeader: req.Header.Get("X-Coder-AI-Governance-Delegated-Key-Id"),
		}
		body := `{"id":"resp_test","object":"response","created_at":0,"status":"completed","model":"gpt-4","output":[{"id":"msg_test","type":"message","role":"assistant","content":[{"type":"output_text","text":"hello"}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	})}
	server := &Server{
		aibridgeRoutingEnabled:   true,
		aibridgeTransportFactory: aibridgeTestFactoryPointer(factory),
	}
	chat := database.Chat{ID: uuid.New(), OwnerID: uuid.New()}

	model, _, err := server.newModelFromConfig(t.Context(), chat, "openai", "gpt-4", chatprovider.ProviderAPIKeys{}, chatprovider.UserAgent(), nil, modelRoute{
		AIProviderID:   providerID,
		AIProviderType: database.AiProviderTypeOpenai,
		APIKeyID:       apiKeyID,
	})
	require.NoError(t, err)
	_, err = model.Generate(t.Context(), fantasy.Call{Prompt: []fantasy.Message{{
		Role:    fantasy.MessageRoleUser,
		Content: []fantasy.MessagePart{fantasy.TextPart{Text: "hello"}},
	}}})
	require.NoError(t, err)

	got := <-seen
	require.Equal(t, providerID, factory.providerID)
	require.Equal(t, aibridge.SourceAgents, factory.source)
	require.True(t, got.ok)
	require.Equal(t, apiKeyID, got.apiKeyID)
	require.Empty(t, got.delegatedHeader)
}
