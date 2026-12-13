package service

import harness "github.com/futrx-com/remote.futrx.com/internal/features/harness"

// NormalizeProviderID canonicalizes a provider identifier; see
// harness.NormalizeProviderID.
func NormalizeProviderID(value string) ProviderID { return harness.NormalizeProviderID(value) }

// ValidProviderID reports whether id is a stable provider identifier; see
// harness.ValidProviderID.
func ValidProviderID(id ProviderID) bool { return harness.ValidProviderID(id) }

// NormalizeApprovalPolicy trims a supported approval policy and otherwise
// returns the default; see harness.NormalizeApprovalPolicy.
func NormalizeApprovalPolicy(policy string) string { return harness.NormalizeApprovalPolicy(policy) }

// ValidApprovalPolicy reports whether policy is supported after trimming.
func ValidApprovalPolicy(policy string) bool { return harness.ValidApprovalPolicy(policy) }

// NormalizeSandboxPolicy trims a supported sandbox policy and otherwise
// returns the default; see harness.NormalizeSandboxPolicy.
func NormalizeSandboxPolicy(policy string) string { return harness.NormalizeSandboxPolicy(policy) }

// ValidSandboxPolicy reports whether policy is supported after trimming.
func ValidSandboxPolicy(policy string) bool { return harness.ValidSandboxPolicy(policy) }

// NormalizePreferenceValue trims a provider preference and rejects values
// outside the persisted grammar; see harness.NormalizePreferenceValue.
func NormalizePreferenceValue(value string) string { return harness.NormalizePreferenceValue(value) }

// ValidPreferenceValue reports whether a provider preference is safe to
// persist after trimming.
func ValidPreferenceValue(value string) bool { return harness.ValidPreferenceValue(value) }
