package middleware

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/yourorg/ssh-key-store/internal/config"
	"github.com/yourorg/ssh-key-store/internal/domain"
)

// jwksKey represents a single key in a JWKS response
type jwksKey struct {
	Kid string `json:"kid"`
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// jwksResponse is the JSON Web Key Set response from Keycloak
type jwksResponse struct {
	Keys []jwksKey `json:"keys"`
}

// jwksCache caches parsed RSA public keys from Keycloak JWKS endpoint.
// It also applies a short negative TTL on miss so we don't hammer the IdP,
// but we do NOT poison the cache: a successful fetch that doesn't contain
// a requested kid is not treated as a full refresh.
type jwksCache struct {
	mu          sync.RWMutex
	keys        map[string]*rsa.PublicKey
	fetchedAt   time.Time
	lastMissAt  time.Time
	ttl         time.Duration
	negativeTTL time.Duration
	url         string
}

func newJWKSCache(url string, ttl time.Duration) *jwksCache {
	return &jwksCache{
		keys:        make(map[string]*rsa.PublicKey),
		ttl:         ttl,
		negativeTTL: 10 * time.Second,
		url:         url,
	}
}

// getKey returns the RSA public key for the given kid, refreshing cache if needed.
func (c *jwksCache) getKey(kid string) (*rsa.PublicKey, error) {
	c.mu.RLock()
	if time.Since(c.fetchedAt) < c.ttl {
		if k, ok := c.keys[kid]; ok {
			c.mu.RUnlock()
			return k, nil
		}
	}
	c.mu.RUnlock()

	// Refresh cache
	c.mu.Lock()
	defer c.mu.Unlock()

	// Double-check after acquiring write lock
	if time.Since(c.fetchedAt) < c.ttl {
		if k, ok := c.keys[kid]; ok {
			return k, nil
		}
	}

	// Short negative-TTL guard: don't hammer JWKS on repeated misses.
	if !c.lastMissAt.IsZero() && time.Since(c.lastMissAt) < c.negativeTTL {
		if k, ok := c.keys[kid]; ok {
			return k, nil
		}
		return nil, fmt.Errorf("key id %q not found in JWKS (cached miss)", kid)
	}

	if err := c.fetch(); err != nil {
		return nil, fmt.Errorf("failed to fetch JWKS: %w", err)
	}

	k, ok := c.keys[kid]
	if !ok {
		// Mark miss but DO NOT treat this as a positive refresh;
		// fetchedAt is only advanced when a caller asks for a kid we have.
		c.lastMissAt = time.Now()
		return nil, fmt.Errorf("key id %q not found in JWKS", kid)
	}
	// We have the key — consider the cache fresh.
	c.fetchedAt = time.Now()
	c.lastMissAt = time.Time{}
	return k, nil
}

// fetch downloads and parses JWKS from Keycloak (must be called with write lock held).
// It only replaces the cached key set on success; fetchedAt is advanced by getKey
// when a caller finds the key it actually needs.
func (c *jwksCache) fetch() error {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(c.url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("JWKS endpoint returned status %d", resp.StatusCode)
	}

	var jwks jwksResponse
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		return err
	}

	newKeys := make(map[string]*rsa.PublicKey, len(jwks.Keys))
	for _, k := range jwks.Keys {
		if k.Kty != "RSA" {
			continue
		}
		// Only accept keys meant for signature verification.
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		// Only accept RSA signing algs we support.
		if k.Alg != "" && k.Alg != "RS256" && k.Alg != "RS384" && k.Alg != "RS512" {
			continue
		}
		pub, err := parseRSAPublicKey(k.N, k.E)
		if err != nil {
			continue
		}
		newKeys[k.Kid] = pub
	}

	c.keys = newKeys
	return nil
}

// parseRSAPublicKey builds an *rsa.PublicKey from base64url-encoded N and E
func parseRSAPublicKey(nStr, eStr string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(nStr)
	if err != nil {
		return nil, fmt.Errorf("failed to decode RSA modulus: %w", err)
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(eStr)
	if err != nil {
		return nil, fmt.Errorf("failed to decode RSA exponent: %w", err)
	}

	n := new(big.Int).SetBytes(nBytes)
	e := new(big.Int).SetBytes(eBytes)

	return &rsa.PublicKey{
		N: n,
		E: int(e.Int64()),
	}, nil
}

// Claims represents the JWT claims we extract from Keycloak tokens
type Claims struct {
	RealmAccess struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
	PreferredUsername string `json:"preferred_username"`
	Email             string `json:"email"`
	// AuthorizedParty (azp) is the OAuth2 client that requested the token.
	// Keycloak sets this to the client_id for public clients; it is the
	// authoritative binding between the token and our API client.
	AuthorizedParty string `json:"azp"`
	jwt.RegisteredClaims
}

// AuthMiddleware validates JWT tokens issued by Keycloak
type AuthMiddleware struct {
	cfg   *config.KeycloakConfig
	cache *jwksCache
}

// NewAuthMiddleware creates an AuthMiddleware that fetches JWKS from Keycloak
func NewAuthMiddleware(cfg *config.KeycloakConfig) *AuthMiddleware {
	return &AuthMiddleware{
		cfg:   cfg,
		cache: newJWKSCache(cfg.JWKSURL, 5*time.Minute),
	}
}

// allowedSigningAlgs lists the RSA signature algorithms we accept on JWTs.
// Keycloak uses RS256 by default; RS384/RS512 are accepted for compatibility.
var allowedSigningAlgs = []string{"RS256", "RS384", "RS512"}

// parseToken validates a raw JWT string and returns its claims.
// Validates: RSA signature (via JWKS), exp, iat, iss, signing alg, and —
// if a ClientID is configured — that the token was issued for our client
// (either via `aud` OR Keycloak's `azp` claim, since public clients on
// Keycloak often get `aud: "account"` and carry the real client in `azp`).
func (m *AuthMiddleware) parseToken(tokenString string) (*Claims, error) {
	expectedIssuer := m.cfg.URL + "/realms/" + m.cfg.Realm
	if m.cfg.Issuer != "" {
		expectedIssuer = m.cfg.Issuer
	}

	token, err := jwt.ParseWithClaims(tokenString, &Claims{},
		func(token *jwt.Token) (interface{}, error) {
			// WithValidMethods below already restricts alg, but keep a defense-in-depth
			// check on the concrete signing method too.
			if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
			}
			kid, _ := token.Header["kid"].(string)
			if kid == "" {
				return nil, fmt.Errorf("missing kid in token header")
			}
			return m.cache.getKey(kid)
		},
		jwt.WithIssuer(expectedIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithValidMethods(allowedSigningAlgs),
	)
	if err != nil {
		return nil, err
	}
	if !token.Valid {
		return nil, fmt.Errorf("token is not valid")
	}
	claims, ok := token.Claims.(*Claims)
	if !ok {
		return nil, fmt.Errorf("invalid claims type")
	}

	// Client binding: the token must be addressed to (or authorized for) us.
	// We accept either:
	//   - `aud` contains our client_id, OR
	//   - `azp` equals our client_id (Keycloak public-client default).
	// This avoids rejecting legitimate Keycloak tokens that only populate `azp`
	// while still blocking tokens issued for a different client in the same realm.
	if m.cfg.ClientID != "" {
		audMatch := false
		for _, a := range claims.Audience {
			if a == m.cfg.ClientID {
				audMatch = true
				break
			}
		}
		if !audMatch && claims.AuthorizedParty != m.cfg.ClientID {
			return nil, fmt.Errorf("token not issued for this client (aud=%v azp=%q)",
				claims.Audience, claims.AuthorizedParty)
		}
	}

	return claims, nil
}

// claimsToUser converts JWT claims to a domain.User
func (m *AuthMiddleware) claimsToUser(claims *Claims) *domain.User {
	username := claims.PreferredUsername
	if username == "" {
		username = claims.Email
	}
	return &domain.User{
		ID:       claims.Subject,
		Username: username,
		Email:    claims.Email,
	}
}

// isAdminClaims checks whether the claims contain the admin role
func (m *AuthMiddleware) isAdminClaims(claims *Claims) bool {
	for _, role := range claims.RealmAccess.Roles {
		if role == m.cfg.AdminRole {
			return true
		}
	}
	return false
}

// Handler returns a Gin middleware that requires a valid Bearer JWT
func (m *AuthMiddleware) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString, err := extractBearerToken(c)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			c.Abort()
			return
		}

		claims, err := m.parseToken(tokenString)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			c.Abort()
			return
		}

		c.Set("user", m.claimsToUser(claims))
		c.Set("isAdmin", m.isAdminClaims(claims))
		c.Next()
	}
}

// Optional returns a Gin middleware that sets user info if a valid token is present,
// but does not block requests without one
func (m *AuthMiddleware) Optional() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenString, err := extractBearerToken(c)
		if err != nil {
			c.Next()
			return
		}

		claims, err := m.parseToken(tokenString)
		if err != nil {
			c.Next()
			return
		}

		c.Set("user", m.claimsToUser(claims))
		c.Set("isAdmin", m.isAdminClaims(claims))
		c.Next()
	}
}

// AdminRequired is a Gin middleware that aborts with 403 if the request is not from an admin
func AdminRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		isAdmin, exists := c.Get("isAdmin")
		if !exists || !isAdmin.(bool) {
			c.JSON(http.StatusForbidden, gin.H{"error": "admin role required"})
			c.Abort()
			return
		}
		c.Next()
	}
}

// extractBearerToken extracts the token string from the Authorization header
func extractBearerToken(c *gin.Context) (string, error) {
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" {
		return "", fmt.Errorf("missing authorization header")
	}
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || parts[0] != "Bearer" {
		return "", fmt.Errorf("invalid authorization header format")
	}
	return parts[1], nil
}
