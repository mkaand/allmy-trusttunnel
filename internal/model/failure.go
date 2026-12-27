package model

import "errors"

// Failure is an allowlisted public code, never a raw backend error or credential.
type Failure string

func (f Failure) Error() string { return string(f) }

const (
 InvalidInput Failure = "invalid_input"
 InvalidUsername Failure = "invalid_username"
 DuplicateUsername Failure = "duplicate_username"
 MissingClient Failure = "missing_client"
 ClientLimit Failure = "client_limit"
 StaleRegistry Failure = "stale_registry"
 UnsupportedEndpoint Failure = "unsupported_endpoint"
 ConfirmationRequired Failure = "confirmation_required"
 RegistryUnavailable Failure = "registry_unavailable"
 RegistryBusy Failure = "registry_busy"
 RegistryReadOnly Failure = "registry_read_only"
 RegistryWriteFailed Failure = "registry_write_failed"
 ExportRejected Failure = "export_rejected"
 ActivationRolledBack Failure = "activation_rolled_back"
 RecoveryRequired Failure = "recovery_required"
 ChangeUnconfirmed Failure = "change_unconfirmed"
 ProfileUnavailable Failure = "profile_unavailable"
 InvalidClientState Failure = "invalid_client_state"
)

func PublicFailure(err error) Failure {
 var code Failure
 if errors.As(err, &code) {
  switch code {
  case InvalidInput, InvalidUsername, DuplicateUsername, MissingClient, ClientLimit, StaleRegistry, UnsupportedEndpoint, ConfirmationRequired, RegistryUnavailable, RegistryBusy, RegistryReadOnly, RegistryWriteFailed, ExportRejected, ActivationRolledBack, RecoveryRequired, ChangeUnconfirmed, ProfileUnavailable, InvalidClientState:
   return code
  }
 }
 return ChangeUnconfirmed
}

type FailureResponse struct { Code Failure `json:"code"` }
