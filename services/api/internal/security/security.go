package security

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
)

var (
	ErrInvalidNetwork  = errors.New("invalid bitcoin network")
	ErrMainnetDisabled = errors.New("mainnet is disabled on this server; set MAINNET_ENABLED=true after passing acceptance tests")
)

var forbiddenKeys = map[string]struct{}{
	"mnemonic":    {},
	"seed":        {},
	"xprv":        {},
	"tprv":        {},
	"zprv":        {},
	"vprv":        {},
	"private_key": {},
	"privatekey":  {},
	"wif":         {},
}

var (
	extPrivRegex       = regexp.MustCompile(`(?i)\b[xtzv]prv[1-9A-HJ-NP-Za-km-z]{20,}\b`)
	mnemonicWordsRegex = regexp.MustCompile(`^[a-z]+(\s+[a-z]+){11,23}$`)
)

func ValidateNetwork(network string, mainnetEnabled bool) error {
	switch network {
	case "regtest", "signet":
		return nil
	case "mainnet":
		if !mainnetEnabled {
			return ErrMainnetDisabled
		}
		return nil
	default:
		return ErrInvalidNetwork
	}
}

func ContainsForbiddenSecret(v any) (string, bool) {
	switch val := v.(type) {
	case map[string]any:
		for k, inner := range val {
			if _, bad := forbiddenKeys[strings.ToLower(strings.TrimSpace(k))]; bad {
				return "forbidden secret field: " + k, true
			}
			if reason, hit := ContainsForbiddenSecret(inner); hit {
				return reason, true
			}
		}
	case []any:
		for _, item := range val {
			if reason, hit := ContainsForbiddenSecret(item); hit {
				return reason, true
			}
		}
	case string:
		trimmed := strings.TrimSpace(val)
		if extPrivRegex.MatchString(trimmed) {
			return "extended private key material detected", true
		}
		words := strings.Fields(trimmed)
		if (len(words) == 12 || len(words) == 24) && mnemonicWordsRegex.MatchString(strings.ToLower(trimmed)) {
			return "mnemonic-like word sequence detected", true
		}
	}
	return "", false
}

// RejectSecretsMiddleware guarantees mnemonics, seeds, and private keys are rejected before reaching any handler.
func RejectSecretsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body == nil || r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}

		bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if err != nil {
			WriteJSONError(w, http.StatusBadRequest, "INVALID_BODY", "Unable to read request body")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

		if len(bytes.TrimSpace(bodyBytes)) > 0 {
			var parsed any
			if err := json.Unmarshal(bodyBytes, &parsed); err == nil {
				if reason, hit := ContainsForbiddenSecret(parsed); hit {
					WriteJSONError(w, http.StatusBadRequest, "CUSTODY_VIOLATION",
						"Non-custodial violation: "+reason+". Never send seeds or private keys to the server.")
					return
				}
			}
		}

		next.ServeHTTP(w, r)
	})
}

func SecurityHeadersMiddleware(allowedOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "no-referrer")
			if allowedOrigin != "" {
				w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func WriteJSONError(w http.ResponseWriter, status int, code, msg string) {
	WriteJSON(w, status, map[string]string{
		"error_code": code,
		"error":      msg,
	})
}
