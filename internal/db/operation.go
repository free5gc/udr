package db

import (
	"context"

	"github.com/free5gc/openapi/models"
)

//go:generate mockgen -source=operation.go -destination=mocks/mock_db.go -package=mocks

// UdrDbOperation owns database operations; HTTP errors and notifications remain in the processor.
// Get methods return ErrNotFound for a missing document. Lists preserve empty results.
// Delete is idempotent. Put retains existing fields and reports existence where callers need it.
// Phase one retains legacy patch semantics and does not guarantee cancellation or atomic writes.
type UdrDbOperation interface {
	UdrSubscriptionDataOperation
	UdrPolicyDataOperation
	UdrApplicationDataOperation
	Close(ctx context.Context) error
}

// SmDataQuery filters provisioned SM data with the existing ignore-case collation.
type SmDataQuery struct {
	Snssai *models.Snssai
	Dnn    string
}

// InfluenceDataQuery preserves the existing AND combination, AnyUE matching and
// internal-group precedence over SUPI. A nil Snssais means the query was omitted;
// a non-nil empty slice preserves an explicitly supplied empty S-NSSAI filter.
type InfluenceDataQuery struct {
	InfluenceIds     []string
	Dnns             []string
	Snssais          []models.Snssai
	InternalGroupIds []string
	Supis            []string
}

type UdrSubscriptionDataOperation interface {
	GetAmf3gppRegistration(ctx context.Context, ueId string) (Document, error)
	PutAmf3gppRegistration(ctx context.Context, ueId string, data Document) error
	PatchAmf3gppRegistration(ctx context.Context, ueId string, patch []models.PatchItem) (Document, Document, error)
	GetAmfNon3gppRegistration(ctx context.Context, ueId string) (Document, error)
	PutAmfNon3gppRegistration(ctx context.Context, ueId string, data Document) error
	PatchAmfNon3gppRegistration(ctx context.Context, ueId string, patch []models.PatchItem) (Document, Document, error)
	GetSmfRegistration(ctx context.Context, ueId string, pduSessionId int32) (Document, error)
	PutSmfRegistration(ctx context.Context, ueId string, pduSessionId int32, data Document) (bool, error)
	DeleteSmfRegistration(ctx context.Context, ueId string, pduSessionId int32) error
	GetSmsf3gppRegistration(ctx context.Context, ueId string) (Document, error)
	PutSmsf3gppRegistration(ctx context.Context, ueId string, data Document) error
	DeleteSmsf3gppRegistration(ctx context.Context, ueId string) error
	GetSmsfNon3gppRegistration(ctx context.Context, ueId string) (Document, error)
	PutSmsfNon3gppRegistration(ctx context.Context, ueId string, data Document) error
	DeleteSmsfNon3gppRegistration(ctx context.Context, ueId string) error
	GetAuthenticationSubscription(ctx context.Context, ueId string) (Document, error)
	PatchAuthenticationSubscription(ctx context.Context, ueId string, patch []models.PatchItem) (Document, Document, error)
	GetAuthenticationStatus(ctx context.Context, ueId string) (Document, error)
	PutAuthenticationStatus(ctx context.Context, ueId string, data Document) error
	GetAuthenticationSoR(ctx context.Context, ueId string) (Document, error)
	PutAuthenticationSoR(ctx context.Context, ueId string, data Document) error
	GetAmData(ctx context.Context, ueId string, servingPlmnId string) (Document, error)
	GetSmfSelectionData(ctx context.Context, ueId string, servingPlmnId string) (Document, error)
	GetSmsData(ctx context.Context, ueId string, servingPlmnId string) (Document, error)
	GetSmsMngData(ctx context.Context, ueId string, servingPlmnId string) (Document, error)
	GetTraceData(ctx context.Context, ueId string, servingPlmnId string) (Document, error)
	GetSharedData(ctx context.Context, sharedDataId string) (Document, error)
	GetOdbData(ctx context.Context, ueId string) (Document, error)
	GetEeProfileData(ctx context.Context, ueId string) (Document, error)
	GetOperatorSpecificData(ctx context.Context, ueId string) (Document, error)
	PatchOperatorSpecificData(ctx context.Context, ueId string, patch []models.PatchItem) (Document, Document, error)
	GetPpData(ctx context.Context, ueId string) (Document, error)
	PatchPpData(ctx context.Context, ueId string, patch []models.PatchItem) (Document, Document, error)
	GetIdentityData(ctx context.Context, ueId string) (Document, error)
	// ListSmfRegistrations matches ueId without case sensitivity.
	ListSmfRegistrations(ctx context.Context, ueId string) ([]Document, error)
	ListSmData(ctx context.Context, ueId, servingPlmnId string, q SmDataQuery) ([]Document, error)
}

type UdrPolicyDataOperation interface {
	GetBdtData(ctx context.Context, bdtReferenceId string) (Document, error)
	PutBdtData(ctx context.Context, bdtReferenceId string, data Document) (bool, error)
	DeleteBdtData(ctx context.Context, bdtReferenceId string) error
	ListBdtData(ctx context.Context) ([]Document, error)
	GetPlmnUePolicySet(ctx context.Context, plmnId string) (Document, error)
	GetSponsorConnectivityData(ctx context.Context, sponsorId string) (Document, error)
	GetUeAmPolicyData(ctx context.Context, ueId string) (Document, error)
	GetUeSmPolicyData(ctx context.Context, ueId string) (Document, error)
	GetUeOperatorSpecificData(ctx context.Context, ueId string) (Document, error)
	PutUeOperatorSpecificData(ctx context.Context, ueId string, data Document) error
	GetUsageMonData(ctx context.Context, ueId string, usageMonId string) (Document, error)
	PutUsageMonData(ctx context.Context, ueId string, usageMonId string, data Document) error
	DeleteUsageMonData(ctx context.Context, ueId string, usageMonId string) error
	GetUePolicySet(ctx context.Context, ueId string) (Document, error)
	PutUePolicySet(ctx context.Context, ueId string, data Document) (bool, error)
	MergePatchUePolicySet(ctx context.Context, ueId string, patch Document) error
	// GetUeSmPolicyDataIgnoreCase matches ueId without case sensitivity.
	GetUeSmPolicyDataIgnoreCase(ctx context.Context, ueId string) (Document, error)
	ListUsageMonData(ctx context.Context, ueId string) ([]Document, error)
	GetUsageMonDataForUe(ctx context.Context, ueId string) (Document, error)
	MergePatchUsageMonData(ctx context.Context, ueId, limitId string, patch Document) error
	PatchUeOperatorSpecificData(ctx context.Context, ueId string, patch []models.PatchItem) error
}

type UdrApplicationDataOperation interface {
	GetInfluenceData(ctx context.Context, influenceId string) (Document, error)
	PutInfluenceData(ctx context.Context, influenceId string, data Document) (bool, error)
	DeleteInfluenceData(ctx context.Context, influenceId string) error
	GetPfd(ctx context.Context, applicationId string) (Document, error)
	PutPfd(ctx context.Context, applicationId string, data Document) (bool, error)
	DeletePfd(ctx context.Context, applicationId string) error
	ListPfds(ctx context.Context) ([]Document, error)
	ListInfluenceData(ctx context.Context, q InfluenceDataQuery) ([]Document, error)
}
