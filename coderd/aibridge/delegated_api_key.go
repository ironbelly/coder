package aibridge

import "context"

type delegatedAPIKeyIDCtxKey struct{}

// WithDelegatedAPIKeyID returns a copy of ctx carrying the Coder API key ID
// that initiated the in-process aibridge request.
func WithDelegatedAPIKeyID(ctx context.Context, apiKeyID string) context.Context {
	return context.WithValue(ctx, delegatedAPIKeyIDCtxKey{}, apiKeyID)
}

// DelegatedAPIKeyIDFromContext returns the API key ID attached by
// [WithDelegatedAPIKeyID].
func DelegatedAPIKeyIDFromContext(ctx context.Context) (string, bool) {
	apiKeyID, ok := ctx.Value(delegatedAPIKeyIDCtxKey{}).(string)
	if !ok || apiKeyID == "" {
		return "", false
	}
	return apiKeyID, true
}
