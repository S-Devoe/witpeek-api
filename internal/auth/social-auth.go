package auth

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/api/idtoken"

	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	"github.com/witpeek/internal/notifications"
	"github.com/witpeek/internal/tokens"
	"github.com/witpeek/internal/users"
)

const (
	applePublicKeysURL = "https://appleid.apple.com/auth/keys"
	appleIssuer        = "https://appleid.apple.com"
	appleKeysTTL       = 6 * time.Hour
)

var googleIssuers = []string{"accounts.google.com", "https://accounts.google.com"}

type SocialAuthProvider string

const (
	ProviderGoogle SocialAuthProvider = "google"
	ProviderApple  SocialAuthProvider = "apple"
)

// SocialLoginRequest is the body for both Google and Apple sign-in.
type SocialLoginRequest struct {
	IDToken    string                                       `json:"idToken" example:"eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9..."`
	DeviceInfo *notifications.RegisterDeviceRequestNoUserID `json:"deviceInfo,omitempty"`
}

func validateSocialLoginRequest(v *validator.Validator, req *SocialLoginRequest) {
	v.Check(strings.TrimSpace(req.IDToken) != "", "idToken must be provided")
	if req.DeviceInfo != nil {
		notifications.ValidateRegisterDeviceRequestWithNoUserID(v, req.DeviceInfo)
	}
}

// socialUserInfo is the verified identity returned by a provider.
type socialUserInfo struct {
	Email         string
	EmailVerified bool
	Provider      SocialAuthProvider
	ProviderID    string
}

// @Accept json
// @Summary Sign in with Google
// @Description Signs in an existing user with a Google ID token. Sign-in only: the Google account's email must belong to a registered Witpeek user.
// @Tags auth
// @Produce json
// @Param body body SocialLoginRequest true "Google ID token and optional device info"
// @Success 200 {object} LoginResponse "Login successful"
// @Router /auth/google [post]
func (h *Handler) GoogleLoginHandler(ctx fiber.Ctx) error {
	return h.socialLogin(ctx, ProviderGoogle, h.verifyGoogleToken)
}

// @Accept json
// @Summary Sign in with Apple
// @Description Signs in an existing user with an Apple identity token. Sign-in only: the Apple ID's email must belong to a registered Witpeek user.
// @Tags auth
// @Produce json
// @Param body body SocialLoginRequest true "Apple identity token and optional device info"
// @Success 200 {object} LoginResponse "Login successful"
// @Router /auth/apple [post]
func (h *Handler) AppleLoginHandler(ctx fiber.Ctx) error {
	return h.socialLogin(ctx, ProviderApple, h.verifyAppleToken)
}

func (h *Handler) socialLogin(ctx fiber.Ctx, provider SocialAuthProvider, verify func(context.Context, string) (*socialUserInfo, error)) error {
	req := new(SocialLoginRequest)
	if err := validations.ReadJSON(ctx, &req); err != nil {
		return responses.BadRequest(ctx, err)
	}

	v := validator.New()
	validateSocialLoginRequest(v, req)
	if !v.Valid() {
		return responses.ValidationFailed(ctx, v.Errors)
	}

	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	info, err := verify(goCtx, req.IDToken)
	if err != nil {
		h.Deps.Logger.PrintInfo("social token verification failed", map[string]string{
			"provider": string(provider),
			"error":    err.Error(),
		})
		return responses.BadRequest(ctx, fmt.Errorf("invalid %s token", provider))
	}

	// Sign-in only: the email links to an existing account, so the provider
	// must have verified it belongs to this person.
	if info.Email == "" {
		return responses.BadRequest(ctx, errors.New("we couldn't get an email from your account, sign in with your email instead"))
	}
	if !info.EmailVerified {
		return responses.BadRequest(ctx, errors.New("this email isn't verified with your provider, sign in with your email instead"))
	}

	user, err := users.GetUserByEmailHelper(h.Deps.Store, info.Email)
	if err != nil {
		if strings.HasPrefix(err.Error(), users.UserNotFoundConst) {
			return responses.NotFound(ctx, fmt.Sprintf("No Witpeek account uses %s. Create an account first, then you can continue with %s.", maskEmail(info.Email), providerName(provider)))
		}
		return responses.ServerError(ctx, err)
	}

	if user.IsSuspended {
		return responses.ForbiddenRequest(ctx, "your account has been suspended, please contact support")
	}

	if !user.IsAccountVerified {
		token, err := tokens.ResendToken(h.Deps.Store, user.ID, helpers.DefaultTokenTTL, helpers.TokenScopeActivation, helpers.DefaultTokenLength)
		if err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"message": "error generating activation OTP token",
			})
			return responses.RateLimitExceeded(ctx, err.Error())
		}
		if err := users.SendActivationOtpEmail(h.Deps, user.Email, token.Plaintext); err != nil {
			h.Deps.Logger.PrintError(err, map[string]string{
				"error":   err.Error(),
				"user_id": user.ID,
				"message": "error sending activation email",
			})
		}
		return responses.ForbiddenRequest(ctx, fmt.Sprintf("email %s is not verified, OTP resent", maskEmail(info.Email)))
	}

	return h.completeLogin(ctx, user, req.DeviceInfo)
}

func providerName(p SocialAuthProvider) string {
	if p == ProviderApple {
		return "Apple"
	}
	return "Google"
}

// verifyGoogleToken checks the ID token's signature against Google's (cached)
// certs, then the issuer and that the audience is one of our client IDs.
func (h *Handler) verifyGoogleToken(ctx context.Context, idToken string) (*socialUserInfo, error) {
	allowed := clientIDs(h.Deps.Config.GoogleClientIDs)
	if len(allowed) == 0 {
		return nil, errors.New("GOOGLE_CLIENT_IDS is not configured")
	}

	// Empty audience: we check it ourselves against the list below.
	payload, err := idtoken.Validate(ctx, idToken, "")
	if err != nil {
		return nil, err
	}
	if !slices.Contains(googleIssuers, payload.Issuer) {
		return nil, fmt.Errorf("unexpected issuer %q", payload.Issuer)
	}
	if !slices.Contains(allowed, payload.Audience) {
		return nil, errors.New("token was not issued for this application")
	}

	email, _ := payload.Claims["email"].(string)
	return &socialUserInfo{
		Email:         strings.TrimSpace(email),
		EmailVerified: claimBool(payload.Claims["email_verified"]),
		Provider:      ProviderGoogle,
		ProviderID:    payload.Subject,
	}, nil
}

type appleClaims struct {
	jwt.RegisteredClaims
	Email         string `json:"email"`
	EmailVerified any    `json:"email_verified"` // bool or "true"/"false"
}

// verifyAppleToken checks the identity token against Apple's JWKS, the issuer,
// expiry, and that the audience is one of our client IDs (bundle/Services IDs).
func (h *Handler) verifyAppleToken(ctx context.Context, idToken string) (*socialUserInfo, error) {
	allowed := clientIDs(h.Deps.Config.AppleClientIDs)
	if len(allowed) == 0 {
		return nil, errors.New("APPLE_CLIENT_IDS is not configured")
	}

	claims := &appleClaims{}
	_, err := jwt.ParseWithClaims(idToken, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("missing kid in token header")
		}
		return appleKeys.get(ctx, kid)
	},
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithIssuer(appleIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, err
	}

	if !slices.ContainsFunc(allowed, func(id string) bool { return slices.Contains(claims.Audience, id) }) {
		return nil, errors.New("token was not issued for this application")
	}

	return &socialUserInfo{
		Email:         strings.TrimSpace(claims.Email),
		EmailVerified: claimBool(claims.EmailVerified),
		Provider:      ProviderApple,
		ProviderID:    claims.Subject,
	}, nil
}

// appleKeyCache holds Apple's signing keys, refetching when stale or when a
// token names a kid we haven't seen (Apple rotates keys).
type appleKeyCache struct {
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

var appleKeys = &appleKeyCache{}

var socialHTTP = &http.Client{Timeout: 10 * time.Second}

func (c *appleKeyCache) get(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if key, ok := c.keys[kid]; ok && time.Since(c.fetchedAt) < appleKeysTTL {
		return key, nil
	}
	// Throttle refetches triggered by unknown kids.
	if time.Since(c.fetchedAt) > time.Minute || c.keys == nil {
		if err := c.refresh(ctx); err != nil {
			return nil, err
		}
	}
	if key, ok := c.keys[kid]; ok {
		return key, nil
	}
	return nil, errors.New("apple public key not found")
}

func (c *appleKeyCache) refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, applePublicKeysURL, nil)
	if err != nil {
		return err
	}
	resp, err := socialHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("fetch apple public keys: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch apple public keys: status %d", resp.StatusCode)
	}

	var body struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return fmt.Errorf("decode apple public keys: %w", err)
	}

	keys := make(map[string]*rsa.PublicKey, len(body.Keys))
	for _, k := range body.Keys {
		if k.Kty != "RSA" {
			continue
		}
		n, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			continue
		}
		e, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	c.keys = keys
	c.fetchedAt = time.Now()
	return nil
}

// clientIDs splits a comma-separated config value, e.g. the iOS, Android and
// web client IDs for Google, or the iOS bundle ID and web Services ID for Apple.
func clientIDs(raw string) []string {
	var out []string
	for p := range strings.SplitSeq(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func claimBool(v any) bool {
	switch b := v.(type) {
	case bool:
		return b
	case string:
		return b == "true"
	}
	return false
}
