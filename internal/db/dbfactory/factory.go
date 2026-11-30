package dbfactory

import (
	"context"
	"fmt"

	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/udr/internal/db/mongodb"
	"github.com/free5gc/udr/pkg/factory"
)

func NewUdrDb(ctx context.Context, cfg *factory.DbConfig) (db.UdrDbOperation, error) {
	if cfg == nil {
		return nil, fmt.Errorf("missing db configuration")
	}
	switch db.DbType(cfg.Type) {
	case db.DbTypeMongoDB:
		if cfg.Mongodb == nil {
			return nil, fmt.Errorf("missing db.mongodb configuration")
		}
		return mongodb.NewUdr(ctx, cfg.Mongodb)
	default:
		return nil, fmt.Errorf("unsupported db type %q", cfg.Type)
	}
}
