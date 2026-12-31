package postgresql

import (
	"context"
	"fmt"
	"strings"

	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/udr/internal/util"
)

func (u *udrPostgres) GetIdentityData(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableIdentityData, "ue_id = $1 OR gpsi = $1", ueId)
}

func (u *udrPostgres) ListSmfRegistrations(ctx context.Context, ueId string) ([]db.Document, error) {
	return u.list(ctx, tableSmfRegistration, "ue_id COLLATE udr_ignore_case = $1", ueId)
}

func (u *udrPostgres) GetUeSmPolicyDataIgnoreCase(ctx context.Context, ueId string) (db.Document, error) {
	return u.getOne(ctx, tableUeSmPolicyData, "ue_id COLLATE udr_ignore_case = $1", ueId)
}

func (u *udrPostgres) ListSmData(
	ctx context.Context, ueId, servingPlmnId string, q db.SmDataQuery,
) ([]db.Document, error) {
	where := "ue_id COLLATE udr_ignore_case = $1 AND serving_plmn_id COLLATE udr_ignore_case = $2"
	args := []interface{}{ueId, servingPlmnId}
	if q.Snssai != nil {
		args = append(args, fmt.Sprint(q.Snssai.Sst))
		where += fmt.Sprintf(" AND snssai_sst = $%d::jsonb", len(args))
		if q.Snssai.Sd != "" {
			args = append(args, q.Snssai.Sd)
			where += fmt.Sprintf(" AND snssai_sd COLLATE udr_ignore_case = $%d", len(args))
		}
	}
	if q.Dnn != "" {
		args = append(args, util.EscapeDnn(q.Dnn))
		// Object keys remain case sensitive even when string values use collation.
		where += fmt.Sprintf(" AND (doc -> 'dnnConfigurations') ? $%d", len(args))
	}
	return u.list(ctx, tableSmData, where, args...)
}

func (u *udrPostgres) ListUsageMonData(ctx context.Context, ueId string) ([]db.Document, error) {
	return u.list(ctx, tableUsageMonData, "ue_id = $1", ueId)
}

func (u *udrPostgres) GetUsageMonDataByLimitId(ctx context.Context, ueId, limitId string) (db.Document, error) {
	return u.getOne(ctx, tableUsageMonData, "ue_id = $1 AND limit_id = $2", ueId, limitId)
}

func (u *udrPostgres) MergePatchUsageMonData(ctx context.Context, ueId, limitId string, patch db.Document) error {
	if err := db.ValidateUsageMonPatch(ueId, limitId, patch); err != nil {
		return err
	}
	return u.mergePatch(ctx, tableUsageMonData, "ue_id = $1 AND limit_id = $2", patch, ueId, limitId)
}

func (u *udrPostgres) ListInfluenceData(ctx context.Context, q db.InfluenceDataQuery) ([]db.Document, error) {
	var filters []string
	var args []interface{}
	if len(q.InfluenceIds) != 0 {
		args = append(args, q.InfluenceIds)
		filters = append(filters, fmt.Sprintf("influence_id = ANY($%d::text[])", len(args)))
	}
	if len(q.Dnns) != 0 {
		args = append(args, q.Dnns)
		filters = append(filters, fmt.Sprintf("dnn = ANY($%d::text[])", len(args)))
	}
	if len(q.InternalGroupIds) != 0 {
		args = append(args, q.InternalGroupIds)
		filters = append(filters, fmt.Sprintf("(internal_group_id = ANY($%d::text[]) OR internal_group_id = 'AnyUE')",
			len(args)))
	} else if len(q.Supis) != 0 {
		args = append(args, q.Supis)
		filters = append(filters, fmt.Sprintf("(supi = ANY($%d::text[]) OR internal_group_id = 'AnyUE')", len(args)))
	}
	if q.Snssais != nil {
		if len(q.Snssais) == 0 {
			// The legacy Mongo query sends an invalid empty $or for this input.
			return nil, fmt.Errorf("empty S-NSSAI filter")
		}
		var matches []string
		for _, snssai := range q.Snssais {
			args = append(args, fmt.Sprint(snssai.Sst), snssai.Sd)
			matches = append(matches, fmt.Sprintf("(snssai_sst = $%d::jsonb AND snssai_sd = $%d)", len(args)-1, len(args)))
		}
		filters = append(filters, "("+strings.Join(matches, " OR ")+")")
	}
	if len(filters) == 0 {
		return []db.Document{}, nil
	}
	return u.list(ctx, tableInfluenceData, strings.Join(filters, " AND "), args...)
}
