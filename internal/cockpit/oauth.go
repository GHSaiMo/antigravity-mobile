package cockpit

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const antigravityUnifiedScope = "https://www.googleapis.com/auth/flexible-api"

var (
	googleOAuthTokenURL = "https://oauth2.googleapis.com/token"
	rawIDBytes          = []byte{107, 106, 109, 107, 106, 106, 108, 106, 108, 106, 111, 99, 107, 119, 46, 55, 50, 41, 41, 51, 52, 104, 50, 104, 107, 54, 57, 40, 63, 104, 105, 111, 44, 46, 53, 54, 53, 48, 50, 110, 61, 110, 106, 105, 63, 42, 116, 59, 42, 42, 41, 116, 61, 53, 53, 61, 54, 63, 47, 41, 63, 40, 57, 53, 52, 46, 63, 52, 46, 116, 57, 53, 55}
	rawSecBytes         = []byte{29, 21, 25, 9, 10, 2, 119, 17, 111, 98, 28, 13, 8, 110, 98, 108, 22, 62, 22, 16, 107, 55, 22, 24, 98, 41, 2, 25, 110, 32, 108, 43, 30, 27, 60}
	rawCloudIDBytes     = []byte{98, 98, 110, 105, 111, 110, 99, 107, 99, 106, 111, 104, 119, 105, 108, 46, 40, 57, 107, 48, 48, 56, 105, 46, 61, 47, 51, 59, 57, 105, 104, 53, 44, 108, 57, 53, 62, 104, 108, 98, 57, 111, 56, 54, 50, 116, 59, 42, 42, 41, 116, 61, 53, 53, 61, 54, 63, 47, 41, 63, 40, 57, 53, 52, 46, 63, 52, 46, 116, 57, 53, 55}
	rawCloudSecBytes    = []byte{29, 21, 25, 9, 10, 2, 119, 99, 3, 11, 13, 42, 28, 109, 8, 13, 30, 25, 106, 11, 14, 62, 48, 119, 3, 34, 17, 23, 45, 8, 106, 0, 46, 41, 2}
)

func decodeXORBytes(src []byte) string {
	buf := make([]byte, len(src))
	for i, b := range src {
		buf[i] = b ^ 0x5a
	}
	return string(buf)
}

func getGoogleOAuthCredentials() (string, string) {
	clientID := os.Getenv("ANTIGRAVITY_OAUTH_CLIENT_ID")
	if clientID == "" {
		clientID = decodeXORBytes(rawIDBytes)
	}
	clientSecret := os.Getenv("ANTIGRAVITY_OAUTH_CLIENT_SECRET")
	if clientSecret == "" {
		clientSecret = decodeXORBytes(rawSecBytes)
	}
	return clientID, clientSecret
}

func getGoogleCloudOAuthCredentials() (string, string) {
	clientID := os.Getenv("ANTIGRAVITY_BUSINESS_OAUTH_CLIENT_ID")
	if clientID == "" {
		clientID = decodeXORBytes(rawCloudIDBytes)
	}
	clientSecret := os.Getenv("ANTIGRAVITY_BUSINESS_OAUTH_CLIENT_SECRET")
	if clientSecret == "" {
		clientSecret = decodeXORBytes(rawCloudSecBytes)
	}
	return clientID, clientSecret
}

// jwtClientID extracts the OAuth client ID (aud or azp) from a JWT id_token without verifying signature.
func jwtClientID(idToken string) string {
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return ""
	}
	payload := parts[1]
	if pad := len(payload) % 4; pad != 0 {
		payload += strings.Repeat("=", 4-pad)
	}
	raw, err := base64.URLEncoding.DecodeString(payload)
	if err != nil {
		raw, err = base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			return ""
		}
	}
	var claims struct {
		Aud json.RawMessage `json:"aud"`
		Azp string          `json:"azp"`
	}
	if json.Unmarshal(raw, &claims) != nil {
		return ""
	}
	if len(claims.Aud) > 0 {
		var audStr string
		if json.Unmarshal(claims.Aud, &audStr) == nil && strings.TrimSpace(audStr) != "" {
			return strings.TrimSpace(audStr)
		}
		var audList []string
		if json.Unmarshal(claims.Aud, &audList) == nil {
			for _, a := range audList {
				if trimmed := strings.TrimSpace(a); trimmed != "" {
					return trimmed
				}
			}
		}
	}
	return strings.TrimSpace(claims.Azp)
}

type cockpitTokenAuthMeta struct {
	UseCloudClient bool
	Unified        bool
	AuthMethod     string
	Scope          string
}

// classifyCockpitTokenAuth determines which Antigravity OAuth client (legacy personal consumer vs.
// Google Cloud / Unified Google Login), credential slot (antigravity vs. antigravity-unified),
// auth_method ("consumer" vs. "business"), and scope string correspond to a Cockpit token record.
func classifyCockpitTokenAuth(oauthClientKey, idToken string, isGCPToS *bool, grantedScopes []string, explicitUnified bool) cockpitTokenAuthMeta {
	consumerClientID, _ := getGoogleOAuthCredentials()
	cloudClientID, _ := getGoogleCloudOAuthCredentials()

	hasFlexibleScope := false
	cleanScopes := make([]string, 0, len(grantedScopes))
	for _, s := range grantedScopes {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		cleanScopes = append(cleanScopes, trimmed)
		if strings.EqualFold(trimmed, antigravityUnifiedScope) {
			hasFlexibleScope = true
		}
	}

	tokenClientID := jwtClientID(idToken)
	idTokenIsCloud := tokenClientID != "" && strings.EqualFold(tokenClientID, cloudClientID)
	idTokenIsConsumer := tokenClientID != "" && strings.EqualFold(tokenClientID, consumerClientID)

	keyNorm := strings.ToLower(strings.TrimSpace(oauthClientKey))
	// Cockpit Tools names its default personal consumer OAuth client (1071006060591-...)
	// "antigravity_enterprise" (DEFAULT_OAUTH_CLIENT_KEY) and its Unified Google Login
	// client (884354919052-..., flexible-api) "antigravity_unified".
	keyIsCockpitDefaultConsumer := keyNorm == "antigravity_enterprise"
	keyIsUnified := strings.Contains(keyNorm, "unified") || strings.Contains(keyNorm, "flexible")
	keyIsConsumer := keyIsCockpitDefaultConsumer ||
		strings.Contains(keyNorm, "consumer") ||
		strings.Contains(keyNorm, "personal") ||
		strings.Contains(keyNorm, "legacy") ||
		(consumerClientID != "" && strings.EqualFold(keyNorm, strings.ToLower(consumerClientID))) ||
		strings.HasPrefix(keyNorm, "1071006060591-")
	keyIsCloud := keyIsUnified ||
		strings.Contains(keyNorm, "business") ||
		strings.Contains(keyNorm, "cloud") ||
		strings.Contains(keyNorm, "gcp") ||
		strings.Contains(keyNorm, "workspace") ||
		(!keyIsCockpitDefaultConsumer && strings.Contains(keyNorm, "enterprise")) ||
		(cloudClientID != "" && strings.EqualFold(keyNorm, strings.ToLower(cloudClientID))) ||
		strings.HasPrefix(keyNorm, "884354919052-")

	gcpToS := isGCPToS != nil && *isGCPToS

	// Guard against client conflict: a token whose id_token explicitly belongs to the legacy
	// consumer OAuth client (1071006060591) must never be written into the unified slot.
	if idTokenIsConsumer {
		return cockpitTokenAuthMeta{
			UseCloudClient: false,
			Unified:        false,
			AuthMethod:     "consumer",
			Scope:          strings.Join(cleanScopes, " "),
		}
	}

	// A personal (non-GCP ToS) token whose id_token aud is the cloud client (884354919052)
	// can only have been issued by Antigravity 2.41+'s Unified Google Login (flexible-api).
	unified := explicitUnified || hasFlexibleScope || keyIsUnified || (idTokenIsCloud && !gcpToS)
	useCloud := unified || idTokenIsCloud || keyIsCloud || (gcpToS && !keyIsConsumer)

	authMethod := "consumer"
	if gcpToS || (!unified && useCloud) {
		authMethod = "business"
	}

	scope := strings.Join(cleanScopes, " ")
	if unified && scope == "" {
		scope = antigravityUnifiedScope
	}

	return cockpitTokenAuthMeta{
		UseCloudClient: useCloud,
		Unified:        unified,
		AuthMethod:     authMethod,
		Scope:          scope,
	}
}

// GoogleTokenResponse represents the response from Google OAuth2 token endpoint.
type GoogleTokenResponse struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int64  `json:"expires_in"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token,omitempty"`
	IDToken      string `json:"id_token,omitempty"`
	Scope        string `json:"scope,omitempty"`
}

// EnsureFreshToken checks if the token is valid for at least 5 more minutes. If not, it refreshes it.
// Returns the updated token data, a boolean indicating whether it was refreshed, and an error if refresh failed.
func EnsureFreshToken(token *CockpitTokenData) (*CockpitTokenData, bool, error) {
	if token == nil {
		return nil, false, fmt.Errorf("token data is nil")
	}

	now := time.Now().Unix()
	// If token has more than 5 minutes (300 seconds) of life and has an access token, it's fresh
	if token.ExpiryTimestamp > now+300 && strings.TrimSpace(token.AccessToken) != "" {
		return token, false, nil
	}

	if strings.TrimSpace(token.RefreshToken) == "" {
		return token, false, fmt.Errorf("missing refresh token to refresh access token")
	}

	authMeta := classifyCockpitTokenAuth(token.OAuthClientKey, token.IDToken, token.IsGCPToS, token.GrantedScopes, false)
	slog.Info(fmt.Sprintf("[Cockpit] Access token expired or expiring soon (expiry: %d, now: %d, cloud_client: %t). Refreshing with Google OAuth...", token.ExpiryTimestamp, now, authMeta.UseCloudClient))
	resp, err := RefreshGoogleOAuthTokenWithClient(token.RefreshToken, authMeta.UseCloudClient)
	if err != nil {
		return token, false, fmt.Errorf("refresh token error: %w", err)
	}

	updated := *token
	updated.AccessToken = resp.AccessToken
	if resp.ExpiresIn > 0 {
		updated.ExpiryTimestamp = now + resp.ExpiresIn
		updated.ExpiresIn = resp.ExpiresIn
	} else {
		updated.ExpiryTimestamp = now + 3600
		updated.ExpiresIn = 3600
	}
	if resp.IDToken != "" {
		updated.IDToken = resp.IDToken
	}
	if rt := strings.TrimSpace(resp.RefreshToken); rt != "" {
		updated.RefreshToken = rt
	}
	if resp.TokenType != "" {
		updated.TokenType = resp.TokenType
	}
	if len(updated.GrantedScopes) == 0 && strings.TrimSpace(resp.Scope) != "" {
		updated.GrantedScopes = CockpitScopeList(strings.Fields(resp.Scope))
	}

	slog.Info(fmt.Sprintf("[Cockpit] Token successfully refreshed, valid until %s", time.Unix(updated.ExpiryTimestamp, 0).Format(time.RFC3339)))
	return &updated, true, nil
}

// RefreshGoogleOAuthToken contacts Google's token endpoint using the default personal OAuth client.
func RefreshGoogleOAuthToken(refreshToken string) (*GoogleTokenResponse, error) {
	return RefreshGoogleOAuthTokenWithClient(refreshToken, false)
}

// RefreshGoogleOAuthTokenWithClient contacts Google's token endpoint to exchange a refresh_token
// for a new access_token using either the personal consumer client or the Google Cloud / Unified client.
func RefreshGoogleOAuthTokenWithClient(refreshToken string, useCloudClient bool) (*GoogleTokenResponse, error) {
	var clientID, clientSecret string
	if useCloudClient {
		clientID, clientSecret = getGoogleCloudOAuthCredentials()
	} else {
		clientID, clientSecret = getGoogleOAuthCredentials()
	}
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("refresh_token", strings.TrimSpace(refreshToken))
	form.Set("grant_type", "refresh_token")

	req, err := http.NewRequest(http.MethodPost, googleOAuthTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := cockpitHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("HTTP request to Google token endpoint failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Google token endpoint returned HTTP %d: %s", resp.StatusCode, truncateCockpitErrSnippet(body, 256))
	}

	var res GoogleTokenResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("failed to parse Google token response: %w", err)
	}

	if strings.TrimSpace(res.AccessToken) == "" {
		return nil, fmt.Errorf("empty access_token received from Google token response")
	}

	return &res, nil
}
