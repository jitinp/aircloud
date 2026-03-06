package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/golang-jwt/jwt/v5"
)

type WalletChallenge struct {
	Address   string `json:"address"`
	Nonce     string `json:"nonce"`
	Message   string `json:"message"`
	IssuedAt  string `json:"issued_at"`
	ExpiresAt string `json:"expires_at"`
	ChainID   int    `json:"chain_id"`
}

type storedChallenge struct {
	WalletChallenge
	expiresAt time.Time
}

type WalletAuthService struct {
	mu           sync.Mutex
	challenges   map[string]storedChallenge
	challengeTTL time.Duration
	tokenTTL     time.Duration
	jwtSecret    []byte
	domain       string
	uri          string
}

func NewWalletAuthService(jwtSecret string, challengeTTL, tokenTTL time.Duration, domain, uri string) *WalletAuthService {
	return &WalletAuthService{
		challenges:   make(map[string]storedChallenge),
		challengeTTL: challengeTTL,
		tokenTTL:     tokenTTL,
		jwtSecret:    []byte(jwtSecret),
		domain:       domain,
		uri:          uri,
	}
}

func (s *WalletAuthService) CreateChallenge(address string, chainID int, statement string) (WalletChallenge, error) {
	normalized, err := normalizeAddress(address)
	if err != nil {
		return WalletChallenge{}, err
	}
	if chainID <= 0 {
		chainID = 1
	}
	if statement == "" {
		statement = "Sign in to Magpie Compute."
	}

	nonce, err := randomNonce(16)
	if err != nil {
		return WalletChallenge{}, fmt.Errorf("generate nonce: %w", err)
	}

	now := time.Now().UTC()
	expires := now.Add(s.challengeTTL)
	message := fmt.Sprintf(
		"%s wants you to sign in with your Ethereum account:\n%s\n\n%s\n\nURI: %s\nVersion: 1\nChain ID: %d\nNonce: %s\nIssued At: %s\nExpiration Time: %s",
		s.domain,
		normalized,
		statement,
		s.uri,
		chainID,
		nonce,
		now.Format(time.RFC3339),
		expires.Format(time.RFC3339),
	)

	challenge := WalletChallenge{
		Address:   normalized,
		Nonce:     nonce,
		Message:   message,
		IssuedAt:  now.Format(time.RFC3339),
		ExpiresAt: expires.Format(time.RFC3339),
		ChainID:   chainID,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.challenges[strings.ToLower(normalized)] = storedChallenge{
		WalletChallenge: challenge,
		expiresAt:       expires,
	}
	return challenge, nil
}

func (s *WalletAuthService) Verify(address, message, signatureHex string) (token string, expiresIn int64, normalizedAddress string, chainID int, err error) {
	normalizedAddress, err = normalizeAddress(address)
	if err != nil {
		return "", 0, "", 0, err
	}

	s.mu.Lock()
	challenge, ok := s.challenges[strings.ToLower(normalizedAddress)]
	if ok && time.Now().After(challenge.expiresAt) {
		delete(s.challenges, strings.ToLower(normalizedAddress))
		ok = false
	}
	if !ok {
		s.mu.Unlock()
		return "", 0, "", 0, fmt.Errorf("challenge not found or expired")
	}
	if message != challenge.Message {
		s.mu.Unlock()
		return "", 0, "", 0, fmt.Errorf("challenge message mismatch")
	}
	delete(s.challenges, strings.ToLower(normalizedAddress))
	s.mu.Unlock()

	recovered, err := recoverPersonalSignAddress(message, signatureHex)
	if err != nil {
		return "", 0, "", 0, fmt.Errorf("verify signature: %w", err)
	}
	if !strings.EqualFold(recovered, normalizedAddress) {
		return "", 0, "", 0, fmt.Errorf("signature address mismatch")
	}

	now := time.Now().UTC()
	expires := now.Add(s.tokenTTL)
	claims := jwt.MapClaims{
		"sub":  normalizedAddress,
		"type": "requester_wallet",
		"iat":  now.Unix(),
		"exp":  expires.Unix(),
	}

	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, signErr := t.SignedString(s.jwtSecret)
	if signErr != nil {
		return "", 0, "", 0, fmt.Errorf("sign JWT: %w", signErr)
	}
	return signed, int64(s.tokenTTL.Seconds()), normalizedAddress, challenge.ChainID, nil
}

func (s *WalletAuthService) ValidateBearer(token string) (string, error) {
	parsed, err := jwt.Parse(token, func(t *jwt.Token) (any, error) {
		_, ok := t.Method.(*jwt.SigningMethodHMAC)
		if !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return s.jwtSecret, nil
	})
	if err != nil || parsed == nil || !parsed.Valid {
		return "", fmt.Errorf("invalid token")
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return "", fmt.Errorf("invalid token claims")
	}
	sub, _ := claims["sub"].(string)
	if sub == "" {
		return "", fmt.Errorf("missing subject claim")
	}
	if _, err := normalizeAddress(sub); err != nil {
		return "", fmt.Errorf("invalid subject claim")
	}
	return sub, nil
}

func normalizeAddress(address string) (string, error) {
	if !common.IsHexAddress(address) {
		return "", fmt.Errorf("invalid ethereum address")
	}
	return common.HexToAddress(address).Hex(), nil
}

func randomNonce(size int) (string, error) {
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func recoverPersonalSignAddress(message, signatureHex string) (string, error) {
	sigHex := strings.TrimPrefix(signatureHex, "0x")
	sig, err := hex.DecodeString(sigHex)
	if err != nil {
		return "", fmt.Errorf("decode signature: %w", err)
	}
	if len(sig) != 65 {
		return "", fmt.Errorf("signature must be 65 bytes")
	}

	sigCopy := make([]byte, len(sig))
	copy(sigCopy, sig)
	if sigCopy[64] >= 27 {
		sigCopy[64] -= 27
	}
	if sigCopy[64] > 1 {
		return "", fmt.Errorf("invalid signature recovery id")
	}

	hash := accounts.TextHash([]byte(message))
	pub, err := crypto.SigToPub(hash, sigCopy)
	if err != nil {
		return "", fmt.Errorf("recover pubkey: %w", err)
	}
	addr := crypto.PubkeyToAddress(*pub)
	return addr.Hex(), nil
}
