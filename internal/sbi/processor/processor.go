package processor

import (
	"errors"

	"github.com/free5gc/openapi"
	"github.com/free5gc/openapi/models"
	"github.com/free5gc/udr/internal/db"
	"github.com/free5gc/udr/internal/logger"
	"github.com/free5gc/udr/internal/util"
	"github.com/free5gc/udr/pkg/app"
)

type Processor struct {
	app.App
	db db.UdrDbOperation
}

func NewProcessor(udr app.App, database db.UdrDbOperation) *Processor {
	return &Processor{App: udr, db: database}
}

// dbResult keeps the existing HTTP error mapping at the processor boundary.
func dbResult(data db.Document, err error) (db.Document, *models.ProblemDetails) {
	if errors.Is(err, db.ErrNotFound) {
		return nil, util.ProblemDetailsNotFound("DATA_NOT_FOUND")
	}
	if err != nil {
		return nil, openapi.ProblemDetailsSystemFailure(err.Error())
	}
	return data, nil
}

func logDeleteError(err error) {
	if err != nil {
		logger.DataRepoLog.Errorf("deleteDataFromDB: %+v", err)
	}
}
