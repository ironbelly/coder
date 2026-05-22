package chatd

import (
	"context"
	"database/sql"
	"maps"
	"net/http"

	"charm.land/fantasy"
	fantasyanthropic "charm.land/fantasy/providers/anthropic"
	fantasyopenai "charm.land/fantasy/providers/openai"
	fantasyopenaicompat "charm.land/fantasy/providers/openaicompat"
	"github.com/google/uuid"
	"golang.org/x/xerrors"

	"github.com/coder/coder/v2/coderd/aibridge"
	"github.com/coder/coder/v2/coderd/database"
	"github.com/coder/coder/v2/coderd/x/chatd/chatdebug"
	"github.com/coder/coder/v2/coderd/x/chatd/chatprovider"
)

const aibridgeLocalBaseURL = "http://coder-aibridge"

type delegatedAPIKeyRoundTripper struct {
	base     http.RoundTripper
	apiKeyID string
}

func (t *delegatedAPIKeyRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := aibridge.WithDelegatedAPIKeyID(req.Context(), t.apiKeyID)
	return t.base.RoundTrip(req.WithContext(ctx))
}

type modelRoute struct {
	AIProviderID   uuid.UUID
	AIProviderType database.AIProviderType
	APIKeyID       string
}

func (p *Server) shouldRouteModelsThroughAIBridge() bool {
	return p.aibridgeRoutingEnabled
}

func (r modelRoute) hasProviderID() bool {
	return r.AIProviderID != uuid.Nil
}

func (p *Server) newModelFromConfig(
	ctx context.Context,
	chat database.Chat,
	providerHint string,
	modelName string,
	providerKeys chatprovider.ProviderAPIKeys,
	userAgent string,
	extraHeaders map[string]string,
	route modelRoute,
) (fantasy.LanguageModel, bool, error) {
	debugSvc := p.debugService()
	debugEnabled := debugSvc != nil && debugSvc.IsEnabled(ctx, chat.ID, chat.OwnerID)

	var httpClient *http.Client
	if p.shouldRouteModelsThroughAIBridge() {
		if !route.hasProviderID() {
			return nil, debugEnabled, xerrors.New("AI Gateway routing requires a concrete AI provider")
		}
		apiKeyID := route.APIKeyID
		if apiKeyID == "" {
			var err error
			apiKeyID, err = p.activeTurnAPIKeyID(ctx, chat.ID)
			if err != nil {
				return nil, debugEnabled, err
			}
		}
		if apiKeyID == "" {
			return nil, debugEnabled, xerrors.New("AI Gateway routing requires the active turn API key ID")
		}

		factoryPtr := p.aibridgeTransportFactory
		if factoryPtr == nil {
			return nil, debugEnabled, xerrors.New("AI Gateway transport factory is not configured")
		}
		factory := factoryPtr.Load()
		if factory == nil || *factory == nil {
			return nil, debugEnabled, xerrors.New("AI Gateway transport factory is not configured")
		}
		rt, err := (*factory).TransportFor(route.AIProviderID, aibridge.SourceAgents)
		if err != nil {
			return nil, debugEnabled, xerrors.Errorf("create AI Gateway transport: %w", err)
		}
		delegatedRT := &delegatedAPIKeyRoundTripper{base: rt, apiKeyID: apiKeyID}
		if debugEnabled {
			httpClient = &http.Client{Transport: &chatdebug.RecordingTransport{Base: delegatedRT}}
		} else {
			httpClient = &http.Client{Transport: delegatedRT}
		}

		providerHint, providerKeys = aibridgeModelProviderInput(route.AIProviderType, providerKeys)
	} else if debugEnabled {
		httpClient = &http.Client{Transport: &chatdebug.RecordingTransport{}}
	}

	model, err := chatprovider.ModelFromConfig(
		providerHint,
		modelName,
		providerKeys,
		userAgent,
		extraHeaders,
		httpClient,
	)
	if err != nil {
		return nil, debugEnabled, err
	}
	if model == nil {
		provider, resolvedModel, resolveErr := chatprovider.ResolveModelWithProviderHint(modelName, providerHint)
		if resolveErr != nil {
			return nil, debugEnabled, resolveErr
		}
		return nil, debugEnabled, xerrors.Errorf(
			"create model for %s/%s returned nil",
			provider,
			resolvedModel,
		)
	}
	return model, debugEnabled, nil
}

func aibridgeModelProviderInput(
	providerType database.AIProviderType,
	providerKeys chatprovider.ProviderAPIKeys,
) (string, chatprovider.ProviderAPIKeys) {
	formatProvider := aibridgeFantasyProviderForType(providerType)
	keys := cloneProviderAPIKeys(providerKeys)
	originalProvider := chatprovider.NormalizeProvider(string(providerType))
	if originalProvider != "" {
		if key := providerKeys.APIKey(originalProvider); key != "" && keys.APIKey(formatProvider) == "" {
			keys.ByProvider[formatProvider] = key
		}
	}
	if keys.APIKey(formatProvider) == "" {
		keys.ByProvider[formatProvider] = "coder-aibridge"
	}
	keys.BaseURLByProvider[formatProvider] = aibridgeBaseURLForProviderType(providerType)
	switch formatProvider {
	case fantasyopenai.Name:
		keys.OpenAI = keys.ByProvider[formatProvider]
	case fantasyanthropic.Name:
		keys.Anthropic = keys.ByProvider[formatProvider]
	}
	return formatProvider, keys
}

func aibridgeFantasyProviderForType(providerType database.AIProviderType) string {
	switch providerType {
	case database.AiProviderTypeOpenai:
		return fantasyopenai.Name
	case database.AiProviderTypeAnthropic, database.AiProviderTypeBedrock:
		return fantasyanthropic.Name
	default:
		return fantasyopenaicompat.Name
	}
}

func aibridgeBaseURLForProviderType(providerType database.AIProviderType) string {
	switch aibridgeFantasyProviderForType(providerType) {
	case fantasyanthropic.Name:
		return aibridgeLocalBaseURL + "/anthropic"
	default:
		return aibridgeLocalBaseURL + "/openai/v1"
	}
}

func cloneProviderAPIKeys(keys chatprovider.ProviderAPIKeys) chatprovider.ProviderAPIKeys {
	cloned := chatprovider.ProviderAPIKeys{
		OpenAI:            keys.OpenAI,
		Anthropic:         keys.Anthropic,
		ByProvider:        make(map[string]string, len(keys.ByProvider)+1),
		BaseURLByProvider: make(map[string]string, len(keys.BaseURLByProvider)+1),
	}
	maps.Copy(cloned.ByProvider, keys.ByProvider)
	maps.Copy(cloned.BaseURLByProvider, keys.BaseURLByProvider)
	return cloned
}

func (p *Server) activeTurnAPIKeyID(ctx context.Context, chatID uuid.UUID) (string, error) {
	apiKeyID, err := p.db.GetLatestChatUserMessageAPIKeyID(ctx, chatID)
	if err != nil {
		if xerrors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", xerrors.Errorf("get active turn API key ID: %w", err)
	}
	if !apiKeyID.Valid {
		return "", nil
	}
	return apiKeyID.String, nil
}

func activeTurnAPIKeyIDFromMessages(messages []database.ChatMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		if msg.Role != database.ChatMessageRoleUser || msg.Visibility == database.ChatMessageVisibilityModel {
			continue
		}
		if msg.APIKeyID.Valid {
			return msg.APIKeyID.String
		}
		return ""
	}
	return ""
}

func (p *Server) modelRouteForConfig(
	ctx context.Context,
	modelConfig database.ChatModelConfig,
) (string, modelRoute, error) {
	if !modelConfig.AIProviderID.Valid {
		if p.shouldRouteModelsThroughAIBridge() {
			return "", modelRoute{}, xerrors.New("AI Gateway routing requires model config AI provider metadata")
		}
		return modelConfig.Provider, modelRoute{}, nil
	}
	provider, err := p.db.GetAIProviderByID(ctx, modelConfig.AIProviderID.UUID)
	if err != nil {
		return "", modelRoute{}, xerrors.Errorf("get AI provider: %w", err)
	}
	if !provider.Enabled {
		return "", modelRoute{}, xerrors.Errorf("AI provider %s is disabled", provider.ID)
	}
	return string(provider.Type), modelRoute{
		AIProviderID:   provider.ID,
		AIProviderType: provider.Type,
	}, nil
}

func (p *Server) resolveModelConfigProviderHintKeysAndRoute(
	ctx context.Context,
	ownerID uuid.UUID,
	modelConfig database.ChatModelConfig,
	fallbackKeys chatprovider.ProviderAPIKeys,
) (string, chatprovider.ProviderAPIKeys, modelRoute, error) {
	providerHint, route, err := p.modelRouteForConfig(ctx, modelConfig)
	if err != nil {
		return "", chatprovider.ProviderAPIKeys{}, modelRoute{}, err
	}
	if !route.hasProviderID() {
		if !fallbackKeys.Empty() && userCanUseProviderKeys(fallbackKeys, providerHint) {
			return providerHint, fallbackKeys, route, nil
		}
		keys, err := p.resolveUserProviderAPIKeys(ctx, ownerID, uuid.Nil)
		if err != nil {
			return "", chatprovider.ProviderAPIKeys{}, modelRoute{}, xerrors.Errorf("resolve provider API keys: %w", err)
		}
		return providerHint, keys, route, nil
	}
	provider := database.AIProvider{ID: route.AIProviderID, Type: route.AIProviderType, Enabled: true}
	providerKeys, err := p.resolveUserProviderAPIKeysForProvider(ctx, ownerID, provider)
	if err != nil {
		return "", chatprovider.ProviderAPIKeys{}, modelRoute{}, xerrors.Errorf("resolve provider API keys: %w", err)
	}
	return providerHint, providerKeys, route, nil
}
