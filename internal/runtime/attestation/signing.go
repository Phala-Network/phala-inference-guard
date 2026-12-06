package attestation

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"golang.org/x/crypto/sha3"
)

const (
	AlgoECDSA   = "ecdsa"
	AlgoEd25519 = "ed25519"
)

// SigningContext is the per-algorithm identifier reported as signing_address,
// signing_algo and signing_public_key in the attestation report. Despite the
// names, it is not a signing key: the private key is discarded as soon as the
// public key is derived, so PIG cannot sign anything with it and does not sign
// responses. Address is a random identifier, fresh for each process, that
// buildReportData binds into the TDX quote's report_data. The field names are
// kept for wire compatibility with the vllm-proxy attestation format.
type SigningContext struct {
	Algo         string
	Address      string
	AddressBytes []byte
	PublicKeyHex string
}

type Signers struct {
	ECDSA   SigningContext
	Ed25519 SigningContext
}

// NewSigners draws one random identifier per algorithm. Each private key is
// generated only to derive the public key and is dropped before returning.
func NewSigners() (Signers, error) {
	ecdsaContext, err := newECDSAContext()
	if err != nil {
		return Signers{}, err
	}
	ed25519Context, err := newEd25519Context()
	if err != nil {
		return Signers{}, err
	}
	return Signers{ECDSA: ecdsaContext, Ed25519: ed25519Context}, nil
}

func (s Signers) Context(algo string) (SigningContext, bool) {
	switch algo {
	case "", AlgoECDSA:
		return s.ECDSA, true
	case AlgoEd25519:
		return s.Ed25519, true
	default:
		return SigningContext{}, false
	}
}

// newECDSAContext returns an Ethereum-style address (Keccak-256 of the public
// key, last 20 bytes) and the raw public key. The private key does not outlive
// this function.
func newECDSAContext() (SigningContext, error) {
	privateKey, err := secp256k1.GeneratePrivateKey()
	if err != nil {
		return SigningContext{}, fmt.Errorf("generate ecdsa key: %w", err)
	}
	publicKey := privateKey.PubKey().SerializeUncompressed()
	if len(publicKey) != 65 || publicKey[0] != 0x04 {
		return SigningContext{}, fmt.Errorf("unexpected ecdsa public key length %d", len(publicKey))
	}
	rawPublicKey := publicKey[1:]
	hasher := sha3.NewLegacyKeccak256()
	_, _ = hasher.Write(rawPublicKey)
	sum := hasher.Sum(nil)
	addressBytes := sum[len(sum)-20:]
	return SigningContext{
		Algo:         AlgoECDSA,
		Address:      "0x" + hex.EncodeToString(addressBytes),
		AddressBytes: append([]byte(nil), addressBytes...),
		PublicKeyHex: hex.EncodeToString(rawPublicKey),
	}, nil
}

// newEd25519Context returns the public key as both address and public key.
// The private key is discarded at generation.
func newEd25519Context() (SigningContext, error) {
	publicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return SigningContext{}, fmt.Errorf("generate ed25519 key: %w", err)
	}
	return SigningContext{
		Algo:         AlgoEd25519,
		Address:      hex.EncodeToString(publicKey),
		AddressBytes: append([]byte(nil), publicKey...),
		PublicKeyHex: hex.EncodeToString(publicKey),
	}, nil
}
